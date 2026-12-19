// Package router: assembly of every HTTP route.
package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	// Registers the generated Swagger spec that /swagger serves.
	_ "github.com/stevensuki/ledgerline-backend/docs"
	"github.com/stevensuki/ledgerline-backend/internal/config"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/handler"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/middleware"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/pkg/validator"
)

// Dependencies: everything the router needs, injected from main.
type Dependencies struct {
	Config       *config.Config
	Logger       *slog.Logger
	TokenManager domain.TokenManager
	Menus        domain.MenuRepository
	Auth         *handler.AuthHandler
	TwoFactor    *handler.TwoFactorHandler
	User         *handler.UserHandler
	Category     *handler.CategoryHandler
	Health       *handler.HealthHandler
	Role         *handler.RoleHandler
	AuditLog     *handler.AuditLogHandler
	Wallet       *handler.WalletHandler
	Budget       *handler.BudgetHandler
	Transaction  *handler.TransactionHandler
	Import       *handler.ImportHandler
	Transfer     *handler.TransferHandler
	Recurring    *handler.RecurringHandler
	Goal         *handler.GoalHandler
	Debt         *handler.DebtHandler
	Reminder     *handler.ReminderHandler
	Insight      *handler.InsightHandler
	Shared       *handler.SharedBudgetHandler
	Job          *handler.JobHandler
}

// New assembles the Gin engine with global middleware and all routes.
func New(deps Dependencies) *gin.Engine {
	if deps.Config.App.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	validator.RegisterGinValidator()

	engine := gin.New()
	engine.RedirectTrailingSlash = true
	engine.HandleMethodNotAllowed = true
	// Forwarded headers are the caller's to write; only the host's own one is believed.
	_ = engine.SetTrustedProxies(nil)
	engine.TrustedPlatform = deps.Config.HTTP.ClientIPHeader

	rateLimiter := middleware.NewRateLimiter(deps.Config.HTTP.RateLimitRPS, deps.Config.HTTP.RateLimitBurst)
	engine.Use(
		middleware.RequestID(),
		middleware.Logger(deps.Logger),
		middleware.Recovery(deps.Logger),
		middleware.SecureHeaders(),
		middleware.CORS(deps.Config.HTTP.AllowedOrigins),
		middleware.Timeout(deps.Config.HTTP.RequestTimeout),
		rateLimiter.Middleware(),
	)

	engine.NoRoute(handler.NotFound)
	engine.NoMethod(handler.MethodNotAllowed)

	engine.GET("/health", deps.Health.Liveness)
	engine.GET("/health/ready", deps.Health.Readiness)

	if !deps.Config.App.IsProduction() {
		engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	v1 := engine.Group("/api/v1")
	registerAuthRoutes(v1, deps)
	registerUserRoutes(v1, deps)
	registerCategoryRoutes(v1, deps)
	registerRoleRoutes(v1, deps)
	registerAuditLogRoutes(v1, deps)
	registerWalletRoutes(v1, deps)
	registerBudgetRoutes(v1, deps)
	registerTransactionRoutes(v1, deps)
	registerTransferRoutes(v1, deps)
	registerRecurringRoutes(v1, deps)
	registerGoalRoutes(v1, deps)
	registerDebtRoutes(v1, deps)
	registerReminderRoutes(v1, deps)
	registerInsightRoutes(v1, deps)
	registerSharedBudgetRoutes(v1, deps)
	// Called by the host's cron, which holds CRON_SECRET rather than a user token.
	v1.GET("/jobs/recurring", deps.Job.RecordRecurring)

	return engine
}

func registerAuthRoutes(rg *gin.RouterGroup, deps Dependencies) {
	auth := rg.Group("/auth")
	{
		auth.POST("/register", deps.Auth.Register)
		auth.POST("/login", deps.Auth.Login)
		auth.POST("/refresh", deps.Auth.Refresh)
		auth.GET("/me", middleware.Authenticate(deps.TokenManager), deps.Auth.Me)
		// The signed-in user's own account: every account has one, so no menu guard.
		auth.PATCH("/me", middleware.Authenticate(deps.TokenManager), deps.Auth.UpdateProfile)
		auth.POST("/change-password", middleware.Authenticate(deps.TokenManager), deps.Auth.ChangePassword)
		auth.POST("/forgot-password", deps.Auth.ForgotPassword)
		auth.POST("/verify-otp", deps.Auth.VerifyOTPResetPassword)
		auth.POST("/reset-password", deps.Auth.ResetPassword)
		// The second step of a sign-in: no session yet, the challenge token is the credential.
		auth.POST("/2fa/verify", deps.Auth.VerifyTwoFactor)
	}

	// The signed-in user's own 2FA settings: every account has them, so no menu guard.
	twoFactor := auth.Group("/2fa", middleware.Authenticate(deps.TokenManager))
	{
		twoFactor.GET("", deps.TwoFactor.Status)
		twoFactor.POST("/setup", deps.TwoFactor.Setup)
		twoFactor.POST("/enable", deps.TwoFactor.Enable)
		twoFactor.POST("/disable", deps.TwoFactor.Disable)
		twoFactor.POST("/recovery-codes", deps.TwoFactor.RegenerateRecoveryCodes)
		twoFactor.DELETE("/trusted-devices", deps.TwoFactor.ForgetTrustedDevices)
	}
}

func registerUserRoutes(rg *gin.RouterGroup, deps Dependencies) {
	users := rg.Group("/users", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuUsers))
	{
		// collection
		users.GET("", deps.User.List)
		users.POST("", deps.User.Create)

		// item
		users.GET("/:id", deps.User.GetByID)
		users.PATCH("/:id", deps.User.Update)
		users.DELETE("/:id", deps.User.Delete)
	}
}

func registerCategoryRoutes(rg *gin.RouterGroup, deps Dependencies) {
	categories := rg.Group("/categories", middleware.Authenticate(deps.TokenManager))
	{
		// static sub-paths first, so none of them can be read as an :id
		// options feed other menus' forms, so they stay outside the menu guard
		categories.GET("/options", deps.Category.OptionsCategoryType)

		categories.Use(middleware.RequireMenuAccess(deps.Menus, domain.MenuCategories))

		// collection
		categories.GET("", deps.Category.List)
		categories.POST("", deps.Category.Create)

		// item
		categories.GET("/:id", deps.Category.GetByID)
		categories.PATCH("/:id", deps.Category.Update)
		categories.DELETE("/:id", deps.Category.Delete)
	}
}

func registerRoleRoutes(rg *gin.RouterGroup, deps Dependencies) {
	roles := rg.Group("/roles", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuRoles))
	{
		// collection
		roles.GET("", deps.Role.List)
		roles.POST("", deps.Role.Create)

		// item
		roles.GET("/:id", deps.Role.GetByID)
		roles.PATCH("/:id", deps.Role.Update)
		roles.DELETE("/:id", deps.Role.Delete)
	}
}

// registerAuditLogRoutes: read-only, and no /:id, so there is nothing to shadow.
func registerAuditLogRoutes(rg *gin.RouterGroup, deps Dependencies) {
	auditLogs := rg.Group("/audit-logs", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuAudit))
	{
		auditLogs.GET("", deps.AuditLog.List)
		auditLogs.GET("/overview", deps.AuditLog.Overview)
		auditLogs.GET("/options", deps.AuditLog.Options)
		auditLogs.GET("/export", deps.AuditLog.Export)
	}
}

func registerWalletRoutes(rg *gin.RouterGroup, deps Dependencies) {
	wallets := rg.Group("/wallets", middleware.Authenticate(deps.TokenManager))
	{
		// static sub-paths first, so none of them can be read as an :id
		// options feed other menus' forms, so they stay outside the menu guard
		wallets.GET("/options", deps.Wallet.Options)

		wallets.Use(middleware.RequireMenuAccess(deps.Menus, domain.MenuWallets))

		wallets.GET("/overview", deps.Wallet.Overview)
		wallets.GET("/net-worth", deps.Wallet.NetWorth)

		// collection
		wallets.GET("", deps.Wallet.List)
		wallets.POST("", deps.Wallet.Create)

		// item
		wallets.GET("/:id", deps.Wallet.GetByID)
		wallets.PATCH("/:id", deps.Wallet.Update)
		wallets.DELETE("/:id", deps.Wallet.Delete)
	}
}

func registerBudgetRoutes(rg *gin.RouterGroup, deps Dependencies) {
	budgets := rg.Group("/budgets", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuBudgets))
	{
		// static sub-paths first, so none of them can be read as an :id
		budgets.GET("/overview", deps.Budget.Overview)

		// collection
		budgets.GET("", deps.Budget.List)
		budgets.POST("", deps.Budget.Create)

		// item
		budgets.GET("/:id", deps.Budget.GetByID)
		budgets.PATCH("/:id", deps.Budget.Update)
		budgets.DELETE("/:id", deps.Budget.Delete)
	}
}

func registerTransactionRoutes(rg *gin.RouterGroup, deps Dependencies) {
	transactions := rg.Group("/transactions", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuTransactions))
	{
		// static sub-paths first, so none of them can be read as an :id
		transactions.GET("/overview", deps.Transaction.Overview)
		transactions.GET("/trend", deps.Transaction.Trend)
		transactions.GET("/frequent", deps.Transaction.Frequent)
		transactions.GET("/export", deps.Transaction.Export)
		transactions.POST("/import/preview", deps.Import.Preview)
		transactions.POST("/import", deps.Import.Import)

		// collection
		transactions.GET("", deps.Transaction.List)
		transactions.POST("", deps.Transaction.Create)

		// item
		transactions.GET("/:id", deps.Transaction.GetByID)
		transactions.PATCH("/:id", deps.Transaction.Update)
		transactions.DELETE("/:id", deps.Transaction.Delete)
	}
}

// registerTransferRoutes: recorded from the same sheet as a transaction, so under the same grant.
func registerTransferRoutes(rg *gin.RouterGroup, deps Dependencies) {
	transfers := rg.Group("/transfers", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuTransactions))
	{
		// collection
		transfers.GET("", deps.Transfer.List)
		transfers.POST("", deps.Transfer.Create)

		// item
		transfers.GET("/:id", deps.Transfer.GetByID)
		transfers.PATCH("/:id", deps.Transfer.Update)
		transfers.DELETE("/:id", deps.Transfer.Delete)
	}
}

func registerRecurringRoutes(rg *gin.RouterGroup, deps Dependencies) {
	recurring := rg.Group("/recurring", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuRecurring))
	{
		// static sub-paths first, so none of them can be read as an :id
		recurring.GET("/overview", deps.Recurring.Overview)

		// collection
		recurring.GET("", deps.Recurring.List)
		recurring.POST("", deps.Recurring.Create)

		// item
		recurring.GET("/:id", deps.Recurring.GetByID)
		recurring.PATCH("/:id", deps.Recurring.Update)
		recurring.DELETE("/:id", deps.Recurring.Delete)
		recurring.POST("/:id/confirm", deps.Recurring.Confirm)
	}
}

func registerGoalRoutes(rg *gin.RouterGroup, deps Dependencies) {
	goals := rg.Group("/goals", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuGoals))
	{
		// static sub-paths first, so none of them can be read as an :id
		goals.GET("/overview", deps.Goal.Overview)

		// collection
		goals.GET("", deps.Goal.List)
		goals.POST("", deps.Goal.Create)

		// item
		goals.GET("/:id", deps.Goal.GetByID)
		goals.PATCH("/:id", deps.Goal.Update)
		goals.DELETE("/:id", deps.Goal.Delete)

		// contributions: money put aside, or taken back out
		goals.GET("/:id/contributions", deps.Goal.ListContributions)
		goals.POST("/:id/contributions", deps.Goal.AddContribution)
		goals.DELETE("/:id/contributions/:contributionId", deps.Goal.DeleteContribution)
	}
}

func registerDebtRoutes(rg *gin.RouterGroup, deps Dependencies) {
	debts := rg.Group("/debts", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuDebts))
	{
		// static sub-paths first, so none of them can be read as an :id
		debts.GET("/overview", deps.Debt.Overview)

		// collection
		debts.GET("", deps.Debt.List)
		debts.POST("", deps.Debt.Create)

		// item
		debts.GET("/:id", deps.Debt.GetByID)
		debts.PATCH("/:id", deps.Debt.Update)
		debts.DELETE("/:id", deps.Debt.Delete)

		// payments: partial or whole, in either direction
		debts.GET("/:id/payments", deps.Debt.ListPayments)
		debts.POST("/:id/payments", deps.Debt.AddPayment)
		debts.DELETE("/:id/payments/:paymentId", deps.Debt.DeletePayment)
	}
}

// registerReminderRoutes: read-only; it states what the other menus hold, so it has its own grant.
func registerReminderRoutes(rg *gin.RouterGroup, deps Dependencies) {
	reminders := rg.Group("/reminders", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuReminders))
	{
		reminders.GET("", deps.Reminder.List)
	}
}

func registerInsightRoutes(rg *gin.RouterGroup, deps Dependencies) {
	insights := rg.Group("/insights", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuInsights))
	{
		insights.GET("", deps.Insight.Get)
	}
}

// registerSharedBudgetRoutes: every call is made as a member; a budget the caller is not on reads as not found.
func registerSharedBudgetRoutes(rg *gin.RouterGroup, deps Dependencies) {
	shared := rg.Group("/shared-budgets", middleware.Authenticate(deps.TokenManager), middleware.RequireMenuAccess(deps.Menus, domain.MenuShared))
	{
		// static sub-paths first, so none of them can be read as an :id
		shared.GET("/invites", deps.Shared.ListInvites)
		shared.POST("/invites/:inviteId/accept", deps.Shared.AcceptInvite)
		shared.POST("/invites/:inviteId/decline", deps.Shared.DeclineInvite)

		// collection
		shared.GET("", deps.Shared.List)
		shared.POST("", deps.Shared.Create)

		// item
		shared.GET("/:id", deps.Shared.Get)
		shared.PATCH("/:id", deps.Shared.Update)
		shared.DELETE("/:id", deps.Shared.Delete)
		shared.POST("/:id/leave", deps.Shared.Leave)

		// members: invited by email, removed by the owner
		shared.POST("/:id/members", deps.Shared.Invite)
		shared.DELETE("/:id/members/:memberId", deps.Shared.RemoveMember)

		// categories: the limit is their sum
		shared.POST("/:id/categories", deps.Shared.CreateCategory)
		shared.PATCH("/:id/categories/:categoryId", deps.Shared.UpdateCategory)
		shared.DELETE("/:id/categories/:categoryId", deps.Shared.DeleteCategory)

		// entries: money into the pot, or spent from it
		shared.GET("/:id/entries", deps.Shared.ListEntries)
		shared.POST("/:id/entries", deps.Shared.AddEntry)
		shared.DELETE("/:id/entries/:entryId", deps.Shared.DeleteEntry)
	}
}
