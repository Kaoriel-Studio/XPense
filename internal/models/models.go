package models

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	KindExpense = "expense"
	KindSavings = "savings"

	GoalLong  = "long"
	GoalShort = "short"

	TxDeposit    = "deposit"
	TxWithdrawal = "withdrawal"

	MaxAmount int64 = 10_000_000_000_000
)

var ErrNotFound = errors.New("не найдено")

type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

type ConflictError struct{ Msg string }

func (e *ConflictError) Error() string { return e.Msg }

func Invalid(format string, a ...any) error  { return &ValidationError{Msg: fmt.Sprintf(format, a...)} }
func Conflict(format string, a ...any) error { return &ConflictError{Msg: fmt.Sprintf(format, a...)} }

var (
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	iconRe  = regexp.MustCompile(`^[a-z0-9-]{1,48}$`)
)

func ValidDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func requireText(field, v string, max int) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return v, Invalid("поле «%s» обязательно", field)
	}
	if len([]rune(v)) > max {
		return v, Invalid("поле «%s» должно быть не длиннее %d символов", field, max)
	}
	return v, nil
}

func optionalText(field, v string, max int) (string, error) {
	v = strings.TrimSpace(v)
	if len([]rune(v)) > max {
		return v, Invalid("поле «%s» должно быть не длиннее %d символов", field, max)
	}
	return v, nil
}

func positiveAmount(field string, v int64) error {
	if v <= 0 {
		return Invalid("%s: значение должно быть больше нуля", field)
	}
	if v > MaxAmount {
		return Invalid("%s: слишком большое значение", field)
	}
	return nil
}

func styleDefaults(icon, color *string, defIcon, defColor string) error {
	*icon = strings.TrimSpace(*icon)
	*color = strings.TrimSpace(*color)
	if *icon == "" {
		*icon = defIcon
	}
	if *color == "" {
		*color = defColor
	}
	if !iconRe.MatchString(*icon) {
		return Invalid("иконка должна быть названием из pixelarticons, например \"coins\"")
	}
	if !colorRe.MatchString(*color) {
		return Invalid("цвет должен быть в формате HEX, например #34d399")
	}
	*color = strings.ToLower(*color)
	return nil
}

type Category struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	CreatedAt string `json:"created_at"`
}

type CategoryInput struct {
	Name  string `json:"name"`
	Icon  string `json:"icon"`
	Color string `json:"color"`
}

func (in *CategoryInput) Validate() error {
	var err error
	if in.Name, err = requireText("название", in.Name, 60); err != nil {
		return err
	}
	return styleDefaults(&in.Icon, &in.Color, "coins", "#94a3b8")
}

type Income struct {
	ID          int64        `json:"id"`
	Title       string       `json:"title"`
	Amount      int64        `json:"amount"`
	TopUp       int64        `json:"topup"`
	Date        string       `json:"date"`
	Note        string       `json:"note"`
	Spent       int64        `json:"spent"`
	Planned     int64        `json:"planned"`
	Saved       int64        `json:"saved"`
	Reserved    int64        `json:"reserved"`
	Remaining   int64        `json:"remaining"`
	CreatedAt   string       `json:"created_at"`
	Allocations []Allocation `json:"allocations"`
}

type IncomeInput struct {
	Title  string `json:"title"`
	Amount int64  `json:"amount"`
	Date   string `json:"date"`
	Note   string `json:"note"`
}

func (in *IncomeInput) Validate() error {
	var err error
	if in.Title, err = requireText("название", in.Title, 100); err != nil {
		return err
	}
	if err = positiveAmount("сумма", in.Amount); err != nil {
		return err
	}
	if !ValidDate(in.Date) {
		return Invalid("дата должна быть в формате ГГГГ-ММ-ДД")
	}
	in.Note, err = optionalText("заметка", in.Note, 500)
	return err
}

type Allocation struct {
	ID              int64   `json:"id"`
	IncomeID        int64   `json:"income_id"`
	IncomeTitle     string  `json:"income_title"`
	IncomeDate      string  `json:"income_date"`
	Kind            string  `json:"kind"`
	Title           string  `json:"title"`
	Amount          int64   `json:"amount"`
	CategoryID      *int64  `json:"category_id"`
	CategoryName    *string `json:"category_name"`
	CategoryIcon    *string `json:"category_icon"`
	CategoryColor   *string `json:"category_color"`
	SavingsGoalID   *int64  `json:"savings_goal_id"`
	SavingsGoalName *string `json:"savings_goal_name"`
	Note            string  `json:"note"`
	Paid            bool    `json:"paid"`
	GroupName       string  `json:"group_name"`
	CreatedAt       string  `json:"created_at"`
}

type AllocationInput struct {
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	Amount        int64  `json:"amount"`
	CategoryID    *int64 `json:"category_id"`
	SavingsGoalID *int64 `json:"savings_goal_id"`
	Note          string `json:"note"`
	Paid          *bool  `json:"paid"`
	GroupName     string `json:"group_name"`
	TakeFromID    *int64 `json:"take_from_id,omitempty"`
}

func (in *AllocationInput) Validate() error {
	var err error
	switch in.Kind {
	case KindExpense:
		in.SavingsGoalID = nil
		if in.Title, err = requireText("название", in.Title, 100); err != nil {
			return err
		}
	case KindSavings:
		if in.SavingsGoalID == nil {
			return Invalid("для перевода в накопления нужно выбрать цель")
		}
		if in.Title, err = optionalText("название", in.Title, 100); err != nil {
			return err
		}
	default:
		return Invalid("тип должен быть \"expense\" или \"savings\"")
	}
	if err = positiveAmount("сумма", in.Amount); err != nil {
		return err
	}
	if in.Kind == KindSavings || in.Paid == nil {
		paid := in.Kind == KindSavings
		in.Paid = &paid
	}
	if in.GroupName, err = optionalText("группа", in.GroupName, 60); err != nil {
		return err
	}
	in.Note, err = optionalText("заметка", in.Note, 500)
	return err
}

func (in *AllocationInput) IsPaid() bool {
	return in.Kind == KindSavings || (in.Paid != nil && *in.Paid)
}

type SavingsGoal struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	Target    int64  `json:"target"`
	Note      string `json:"note"`
	Kind      string `json:"kind"`
	DueDate   string `json:"due_date"`
	Archived  bool   `json:"archived"`
	Balance   int64  `json:"balance"`
	Deposited int64  `json:"deposited"`
	Withdrawn int64  `json:"withdrawn"`
	CreatedAt string `json:"created_at"`
}

type SavingsGoalInput struct {
	Name           string `json:"name"`
	Icon           string `json:"icon"`
	Color          string `json:"color"`
	Target         int64  `json:"target"`
	Note           string `json:"note"`
	Kind           string `json:"kind"`
	DueDate        string `json:"due_date"`
	Archived       bool   `json:"archived"`
	InitialBalance int64  `json:"initial_balance,omitempty"`
}

func (in *SavingsGoalInput) Validate() error {
	var err error
	if in.Name, err = requireText("название", in.Name, 60); err != nil {
		return err
	}
	if in.Target < 0 || in.Target > MaxAmount {
		return Invalid("целевая сумма должна быть от 0 до %d", MaxAmount)
	}
	if in.InitialBalance < 0 || in.InitialBalance > MaxAmount {
		return Invalid("начальный остаток не может быть отрицательным")
	}
	if in.Note, err = optionalText("заметка", in.Note, 500); err != nil {
		return err
	}
	switch in.Kind {
	case "":
		in.Kind = GoalLong
	case GoalLong, GoalShort:
	default:
		return Invalid("тип цели должен быть \"long\" или \"short\"")
	}
	if in.DueDate = strings.TrimSpace(in.DueDate); in.DueDate != "" && !ValidDate(in.DueDate) {
		return Invalid("срок должен быть в формате ГГГГ-ММ-ДД")
	}
	return styleDefaults(&in.Icon, &in.Color, "archive", "#818cf8")
}

type SavingsTransaction struct {
	ID           int64   `json:"id"`
	GoalID       int64   `json:"goal_id"`
	GoalName     string  `json:"goal_name"`
	Kind         string  `json:"kind"`
	Amount       int64   `json:"amount"`
	Date         string  `json:"date"`
	Note         string  `json:"note"`
	AllocationID *int64  `json:"allocation_id"`
	IncomeID     *int64  `json:"income_id"`
	IncomeTitle  *string `json:"income_title"`
	CreatedAt    string  `json:"created_at"`
	Transfer     bool    `json:"transfer"`
}

type SavingsTransferInput struct {
	ToGoalID int64  `json:"to_goal_id"`
	Amount   int64  `json:"amount"`
	Date     string `json:"date"`
	Note     string `json:"note"`
}

func (in *SavingsTransferInput) Validate() error {
	if in.ToGoalID <= 0 {
		return Invalid("выберите цель для перевода")
	}
	op := SavingsTransactionInput{Kind: TxDeposit, Amount: in.Amount, Date: in.Date, Note: in.Note}
	err := op.Validate()
	in.Note = op.Note
	return err
}

type GoalToIncomeInput struct {
	EnvelopeID  int64  `json:"envelope_id"`
	NewEnvelope string `json:"new_envelope"`
	Paid        bool   `json:"paid"`
	CategoryID  *int64 `json:"category_id"`
	IncomeID    int64  `json:"income_id"`
	Amount      int64  `json:"amount"`
	Date        string `json:"date"`
	Note        string `json:"note"`
}

type LinkWithdrawalInput struct {
	IncomeID   int64  `json:"income_id"`
	Title      string `json:"title"`
	CategoryID *int64 `json:"category_id"`
}

func (in *LinkWithdrawalInput) Validate() error {
	if in.IncomeID <= 0 {
		return Invalid("выберите доход")
	}
	var err error
	in.Title, err = optionalText("название", in.Title, 100)
	return err
}

type GoalToIncomeResult struct {
	IncomeID   int64 `json:"income_id"`
	EnvelopeID int64 `json:"envelope_id"`
}

func (in *GoalToIncomeInput) Validate() error {
	if in.EnvelopeID <= 0 && in.IncomeID <= 0 {
		return Invalid("выберите конверт или доход для перевода")
	}
	var err error
	if in.NewEnvelope, err = optionalText("название", in.NewEnvelope, 100); err != nil {
		return err
	}
	if in.EnvelopeID > 0 && in.NewEnvelope != "" {
		return Invalid("укажите либо существующий конверт, либо новый")
	}
	if in.Paid && in.NewEnvelope == "" {
		return Invalid("укажите, на что потрачены деньги")
	}
	op := SavingsTransactionInput{Kind: TxWithdrawal, Amount: in.Amount, Date: in.Date, Note: in.Note}
	err = op.Validate()
	in.Note = op.Note
	return err
}

type SavingsTransactionInput struct {
	Kind   string `json:"kind"`
	Amount int64  `json:"amount"`
	Date   string `json:"date"`
	Note   string `json:"note"`
}

func (in *SavingsTransactionInput) Validate() error {
	if in.Kind != TxDeposit && in.Kind != TxWithdrawal {
		return Invalid("тип должен быть \"deposit\" или \"withdrawal\"")
	}
	if err := positiveAmount("сумма", in.Amount); err != nil {
		return err
	}
	if !ValidDate(in.Date) {
		return Invalid("дата должна быть в формате ГГГГ-ММ-ДД")
	}
	var err error
	in.Note, err = optionalText("заметка", in.Note, 500)
	return err
}

type Template struct {
	ID        int64          `json:"id"`
	Name      string         `json:"name"`
	Items     []TemplateItem `json:"items"`
	Total     int64          `json:"total"`
	CreatedAt string         `json:"created_at"`
}

type TemplateItem struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	Amount        int64  `json:"amount"`
	CategoryID    *int64 `json:"category_id"`
	SavingsGoalID *int64 `json:"savings_goal_id"`
	GroupName     string `json:"group_name"`
	FillRest      bool   `json:"fill_rest"`
}

type TemplateInput struct {
	Name  string              `json:"name"`
	Items []TemplateItemInput `json:"items"`
}

type TemplateItemInput struct {
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	Amount        int64  `json:"amount"`
	CategoryID    *int64 `json:"category_id"`
	SavingsGoalID *int64 `json:"savings_goal_id"`
	GroupName     string `json:"group_name"`
	FillRest      bool   `json:"fill_rest"`
}

func (in *TemplateInput) Validate() error {
	var err error
	if in.Name, err = requireText("название", in.Name, 60); err != nil {
		return err
	}
	if len(in.Items) == 0 {
		return Invalid("в шаблоне должен быть хотя бы один пункт")
	}
	if len(in.Items) > 50 {
		return Invalid("в шаблоне может быть не больше 50 пунктов")
	}
	rest := 0
	for i := range in.Items {
		it := &in.Items[i]
		if it.FillRest {
			if rest++; rest > 1 {
				return Invalid("«весь остаток» может быть только у одной строки")
			}
			it.Amount = 0
		}
		switch it.Kind {
		case KindExpense:
			it.SavingsGoalID = nil
			if it.Title, err = requireText(fmt.Sprintf("пункт %d: название", i+1), it.Title, 100); err != nil {
				return err
			}
		case KindSavings:
			if it.SavingsGoalID == nil {
				return Invalid("пункт %d: нужно выбрать цель накоплений", i+1)
			}
			if it.Title, err = optionalText("название", it.Title, 100); err != nil {
				return err
			}
		default:
			return Invalid("пункт %d: тип должен быть \"expense\" или \"savings\"", i+1)
		}
		if it.Amount < 0 || it.Amount > MaxAmount {
			return Invalid("пункт %d: сумма вне допустимого диапазона", i+1)
		}
		if it.GroupName, err = optionalText("группа", it.GroupName, 60); err != nil {
			return err
		}
	}
	return nil
}

type Profile struct {
	Level        int64 `json:"level"`
	XP           int64 `json:"xp"`
	LevelXPStart int64 `json:"level_xp_start"`
	LevelXPNext  int64 `json:"level_xp_next"`
	XPUnit       int64 `json:"xp_unit"`
	XPUnitAuto   int64 `json:"xp_unit_auto"`
}

type Totals struct {
	Received  int64 `json:"received"`
	TopUp     int64 `json:"topup"`
	Spent     int64 `json:"spent"`
	Planned   int64 `json:"planned"`
	Saved     int64 `json:"saved"`
	Reserved  int64 `json:"reserved"`
	Remaining int64 `json:"remaining"`
}

type Summary struct {
	Profile        Profile `json:"profile"`
	AllTime        Totals  `json:"all_time"`
	ThisMonth      Totals  `json:"this_month"`
	SavingsBalance int64   `json:"savings_balance"`
	SavingsTarget  int64   `json:"savings_target"`
	ReserveBalance int64   `json:"reserve_balance"`
	IncomeCount    int64   `json:"income_count"`
}

type CategorySlice struct {
	CategoryID *int64 `json:"category_id"`
	Name       string `json:"name"`
	Icon       string `json:"icon"`
	Color      string `json:"color"`
	Amount     int64  `json:"amount"`
}

type GrowthPoint struct {
	Date    string `json:"date"`
	Balance int64  `json:"balance"`
}

type IncomeComparison struct {
	IncomeID    int64   `json:"income_id"`
	Title       string  `json:"title"`
	Date        string  `json:"date"`
	Amount      int64   `json:"amount"`
	Spent       int64   `json:"spent"`
	Planned     int64   `json:"planned"`
	Saved       int64   `json:"saved"`
	Reserved    int64   `json:"reserved"`
	Remaining   int64   `json:"remaining"`
	SavingsRate float64 `json:"savings_rate"`
}

type Analytics struct {
	Mode          string             `json:"mode"`
	From          string             `json:"from,omitempty"`
	To            string             `json:"to,omitempty"`
	Income        *Income            `json:"income,omitempty"`
	Breakdown     Totals             `json:"breakdown"`
	ByCategory    []CategorySlice    `json:"by_category"`
	SavingsGrowth []GrowthPoint      `json:"savings_growth"`
	Comparison    []IncomeComparison `json:"comparison"`
	Deposits      int64              `json:"deposits"`
	Withdrawals   int64              `json:"withdrawals"`
}
