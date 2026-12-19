// Package postgres: GORM repositories; the GORM-tagged models live in the model subpackage.
package postgres

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

// resourceErrors: templates for the failures the database raises on its own.
type resourceErrors struct {
	notFound *domain.Error
	conflict *domain.Error
	invalid  *domain.Error // a foreign key pointing at nothing
}

// wrap translates a GORM error into this resource's domain error; op stays in the log only.
func (r resourceErrors) wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	cause := fmt.Errorf("%s: %w", op, err)

	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return pick(r.notFound, domain.NotFound(domain.CodeNotFound, "resource not found")).WithCause(cause)
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return pick(r.conflict, domain.Conflict(domain.CodeConflict, "resource already exists")).WithCause(cause)
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return pick(r.invalid, domain.InvalidInput(domain.CodeInvalidInput, "a referenced record does not exist")).WithCause(cause)
	default:
		return cause
	}
}

func pick(e, fallback *domain.Error) *domain.Error {
	if e == nil {
		return fallback
	}
	return e
}

var (
	userErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeUserNotFound, "user not found"),
		conflict: domain.Conflict(domain.CodeUserEmailTaken, "email is already registered"),
		invalid:  domain.InvalidInput(domain.CodeUserInvalidRole, "role_id does not refer to an existing role").WithField("role_id"),
	}

	categoryErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeCategoryNotFound, "category not found"),
		conflict: domain.Conflict(domain.CodeCategoryNameTaken, "a category with that name already exists").WithField("name"),
		invalid:  domain.InvalidInput(domain.CodeCategoryInvalidMaster, "category_id does not refer to an existing master category").WithField("category_id"),
	}

	roleErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeRoleNotFound, "role not found"),
		conflict: domain.Conflict(domain.CodeRoleNameTaken, "a role with that name already exists").WithField("name"),
		invalid:  domain.InvalidInput(domain.CodeRoleInvalidMenu, "one of the menu ids does not exist").WithField("permissions"),
	}

	walletErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeWalletNotFound, "wallet not found"),
		conflict: domain.Conflict(domain.CodeWalletNameTaken, "a wallet with that name already exists").WithField("name"),
	}

	budgetErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeBudgetNotFound, "budget not found"),
		conflict: domain.Conflict(domain.CodeBudgetCategoryTaken, "a budget for that category already exists").WithField("category_id"),
		invalid:  domain.InvalidInput(domain.CodeBudgetInvalidCategory, "category_id does not refer to an existing category").WithField("category_id"),
	}

	transactionErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeTransactionNotFound, "transaction not found"),
		invalid:  domain.InvalidInput(domain.CodeTransactionInvalidCategory, "category_id does not refer to an existing category").WithField("category_id"),
	}

	transferErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeTransferNotFound, "transfer not found"),
		invalid:  domain.InvalidInput(domain.CodeTransferInvalidWallet, "a transfer names a wallet that does not exist"),
	}

	recurringErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeRecurringNotFound, "recurring item not found"),
		invalid:  domain.InvalidInput(domain.CodeRecurringInvalidData, "category_id or wallet_id does not refer to an existing record"),
	}

	goalErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeGoalNotFound, "goal not found"),
		conflict: domain.Conflict(domain.CodeGoalNameTaken, "a goal with that name already exists").WithField("name"),
		invalid:  domain.InvalidInput(domain.CodeGoalInvalidWallet, "wallet_id does not refer to an existing wallet").WithField("wallet_id"),
	}

	goalContributionErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeGoalContributionNotFound, "contribution not found"),
		invalid:  domain.InvalidInput(domain.CodeGoalNotFound, "goal_id does not refer to an existing goal"),
	}

	debtErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeDebtNotFound, "debt not found"),
		invalid:  domain.InvalidInput(domain.CodeDebtInvalidWallet, "wallet_id does not refer to an existing wallet").WithField("wallet_id"),
	}

	debtPaymentErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeDebtPaymentNotFound, "payment not found"),
		invalid:  domain.InvalidInput(domain.CodeDebtInvalidWallet, "wallet_id does not refer to an existing wallet").WithField("wallet_id"),
	}

	sharedBudgetErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeSharedBudgetNotFound, "shared budget not found"),
	}

	sharedMemberErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeSharedMemberNotFound, "member not found"),
		conflict: domain.Conflict(domain.CodeSharedMemberExists, "that person is already on this budget or invited to it").WithField("email"),
	}

	sharedInviteErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeSharedInviteNotFound, "invitation not found"),
		conflict: domain.Conflict(domain.CodeSharedMemberExists, "you are already a member of this budget"),
	}

	sharedCategoryErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeSharedCategoryNotFound, "shared category not found"),
		conflict: domain.Conflict(domain.CodeSharedCategoryNameTaken, "this budget already has a category by that name").WithField("name"),
	}

	sharedEntryErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeSharedEntryNotFound, "entry not found"),
		invalid:  domain.InvalidInput(domain.CodeSharedEntryInvalidCategory, "category_id does not refer to a category of this budget").WithField("category_id"),
	}

	masterCategoryErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeMasterCategoryNotFound, "master category not found"),
		conflict: domain.Conflict(domain.CodeMasterCategoryNameTaken, "a master category with that name already exists").WithField("name"),
	}

	menuErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeMenuNotFound, "menu not found"),
	}

	auditLogErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeAuditLogNotFound, "audit log not found"),
	}

	passwordResetTokenErrors = resourceErrors{
		notFound: domain.NotFound(domain.CodeNotFound, "password reset token not found"),
	}
)
