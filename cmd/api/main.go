package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/stevensuki/ledgerline-backend/internal/config"
	"github.com/stevensuki/ledgerline-backend/internal/database"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/handler"
	"github.com/stevensuki/ledgerline-backend/internal/delivery/http/router"
	"github.com/stevensuki/ledgerline-backend/internal/domain"
	"github.com/stevensuki/ledgerline-backend/internal/repository/postgres"
	"github.com/stevensuki/ledgerline-backend/internal/scheduler"
	"github.com/stevensuki/ledgerline-backend/internal/server"
	"github.com/stevensuki/ledgerline-backend/internal/service"
	"github.com/stevensuki/ledgerline-backend/pkg/hash"
	"github.com/stevensuki/ledgerline-backend/pkg/jwt"
	"github.com/stevensuki/ledgerline-backend/pkg/logger"
	"github.com/stevensuki/ledgerline-backend/pkg/mailer"
	"github.com/stevensuki/ledgerline-backend/pkg/otp"
	"github.com/stevensuki/ledgerline-backend/pkg/secretbox"
	"github.com/stevensuki/ledgerline-backend/pkg/totp"
)

// @title						LedgerLine API
// @version					1.0
// @description				LedgerLine backend API.
// @termsOfService				https://example.com/terms
// @contact.name				Tim LedgerLine
// @contact.email				dev@example.com
// @license.name				MIT
// @host						localhost:8080
// @BasePath					/api/v1
// @schemes					http https
// @securityDefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
// @description				Fill with: Bearer {token}
func main() {
	if err := run(); err != nil {
		slog.Error("application stopped because of an error", slog.Any("error", err))
		os.Exit(1)
	}
}

// run separates startup logic from main so defer still runs on error.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := logger.New(cfg.Log.Level, cfg.Log.Format).With(
		slog.String("service", cfg.App.Name),
		slog.String("env", cfg.App.Env),
	)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.New(ctx, cfg.Database, log, !cfg.App.IsProduction())
	if err != nil {
		return err
	}
	defer func() { _ = database.Close(db) }()
	log.Info("database connected")

	userRepo := postgres.NewUserRepository(db)
	categoryRepo := postgres.NewCategoryRepository(db)
	passwordResetTokenRepo := postgres.NewPasswordResetTokenRepository(db)
	roleRepo := postgres.NewRoleRepository(db)
	menuRepo := postgres.NewMenuRepository(db)
	txManager := postgres.NewTxManager(db)
	auditLogRepo := postgres.NewAuditLogRepository(db)
	walletRepo := postgres.NewWalletRepository(db)
	budgetRepo := postgres.NewBudgetRepository(db)
	transactionRepo := postgres.NewTransactionRepository(db)
	transferRepo := postgres.NewTransferRepository(db)
	recurringRepo := postgres.NewRecurringRepository(db)
	goalRepo := postgres.NewGoalRepository(db)
	debtRepo := postgres.NewDebtRepository(db)
	twoFactorRepo := postgres.NewTwoFactorRepository(db)
	sharedBudgetRepo := postgres.NewSharedBudgetRepository(db)

	hasher := hash.NewBcrypt(0)
	tokenManager := jwt.NewManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTokenTTL, cfg.JWT.RefreshTokenTTL, cfg.JWT.ResetTokenTTL).
		WithTwoFactorTTL(cfg.TwoFactor.ChallengeTTL)
	otpGenerator := otp.NewGenerator(cfg.OTP.Length)

	var mail domain.Mailer = mailer.NewLog(log)
	if cfg.SMTP.Enabled {
		smtpMailer, err := mailer.NewSMTP(mailer.Config{
			Host:        cfg.SMTP.Host,
			Port:        cfg.SMTP.Port,
			Username:    cfg.SMTP.Username,
			Password:    cfg.SMTP.Password,
			FromName:    cfg.SMTP.FromName,
			FromAddress: cfg.SMTP.FromAddress,
			AppName:     cfg.App.Name,
			Timeout:     cfg.SMTP.Timeout,
			TLS:         cfg.SMTP.TLS,
		})
		if err != nil {
			return err
		}
		mail = smtpMailer
	}

	userService := service.NewUserService(userRepo, hasher, auditLogRepo)
	categoryService := service.NewCategoryService(categoryRepo, budgetRepo, transactionRepo, auditLogRepo)
	secretBox, err := secretbox.New(cfg.TwoFactor.Key(cfg.JWT.Secret))
	if err != nil {
		return err
	}
	twoFactorService := service.NewTwoFactorService(twoFactorRepo, userRepo, hasher, totp.New(), secretBox, txManager, auditLogRepo, cfg.TwoFactor.Issuer, cfg.TwoFactor.TrustedDeviceTTL)
	authService := service.NewAuthService(userRepo, hasher, tokenManager, mail, otpGenerator, passwordResetTokenRepo, menuRepo, txManager, cfg.OTP.TTL, auditLogRepo, twoFactorService)
	roleService := service.NewRoleService(roleRepo, auditLogRepo)
	auditLogService := service.NewAuditLogService(auditLogRepo)
	walletService := service.NewWalletService(walletRepo, auditLogRepo, userRepo, debtRepo)
	budgetService := service.NewBudgetService(budgetRepo, categoryRepo, auditLogRepo, userRepo)
	transactionService := service.NewTransactionService(transactionRepo, categoryRepo, walletRepo, auditLogRepo, userRepo)
	transferService := service.NewTransferService(transferRepo, walletRepo, auditLogRepo)
	importService := service.NewImportService(transactionRepo, transferRepo, categoryRepo, walletRepo, txManager, auditLogRepo)
	recurringService := service.NewRecurringService(recurringRepo, categoryRepo, walletRepo, transactionService, txManager, auditLogRepo, userRepo)
	goalService := service.NewGoalService(goalRepo, walletRepo, transactionRepo, txManager, auditLogRepo, userRepo)
	debtService := service.NewDebtService(debtRepo, walletRepo, txManager, auditLogRepo, userRepo)
	reminderService := service.NewReminderService(recurringService, budgetService, goalService, debtService)
	insightService := service.NewInsightService(transactionRepo, recurringRepo, userRepo)
	sharedBudgetService := service.NewSharedBudgetService(sharedBudgetRepo, userRepo, txManager, auditLogRepo)

	engine := router.New(router.Dependencies{
		Config:       cfg,
		Logger:       log,
		TokenManager: tokenManager,
		Menus:        menuRepo,
		Auth:         handler.NewAuthHandler(authService),
		TwoFactor:    handler.NewTwoFactorHandler(twoFactorService),
		User:         handler.NewUserHandler(userService),
		Category:     handler.NewCategoryHandler(categoryService),
		Health:       handler.NewHealthHandler(db, cfg.App.Version),
		Role:         handler.NewRoleHandler(roleService),
		AuditLog:     handler.NewAuditLogHandler(auditLogService),
		Wallet:       handler.NewWalletHandler(walletService),
		Budget:       handler.NewBudgetHandler(budgetService),
		Transaction:  handler.NewTransactionHandler(transactionService),
		Import:       handler.NewImportHandler(importService),
		Transfer:     handler.NewTransferHandler(transferService),
		Recurring:    handler.NewRecurringHandler(recurringService),
		Goal:         handler.NewGoalHandler(goalService),
		Debt:         handler.NewDebtHandler(debtService),
		Reminder:     handler.NewReminderHandler(reminderService),
		Insight:      handler.NewInsightHandler(insightService),
		Shared:       handler.NewSharedBudgetHandler(sharedBudgetService),
		Job:          handler.NewJobHandler(recurringService, cfg.Cron.Secret),
	})

	var jobs sync.WaitGroup
	if cfg.Recurring.AutoInterval > 0 {
		jobs.Go(func() {
			scheduler.Every(ctx, cfg.Recurring.AutoInterval, "recurring", log, recurringService.RecordDue)
		})
	}
	// Ends before the deferred database close, so a payment is never cut off halfway.
	defer jobs.Wait()
	defer stop()

	return server.New(cfg.HTTP, engine, log).Run(ctx)
}
