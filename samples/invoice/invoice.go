package billing

import "fmt"

const maxRetries = 3

var DefaultCurrency = "EUR"

type Payer interface {
	Pay(amount int) error
}

type Invoice struct {
	ID       string
	amount   int
	currency string
}

func (inv *Invoice) Pay(amount int) error {
	total := inv.amount + amount
	for i := 0; i < maxRetries; i++ {
		if err := charge(total, inv.currency); err == nil {
			return nil
		}
	}
	fmt.Println("charge failed", inv.ID, total, DefaultCurrency)
	return nil
}

func charge(sum int, currency string) error {
	_ = sum
	return nil
}
