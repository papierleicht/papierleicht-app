package app

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const shopKeyringService = "de.papierleicht.shops"

// shopSystemVault keeps shop credentials in the system keyring.
type shopSystemVault struct{}

func (shopSystemVault) Get(id string) (string, error) { return keyring.Get(shopKeyringService, id) }
func (shopSystemVault) Set(id, value string) error    { return keyring.Set(shopKeyringService, id, value) }
func (shopSystemVault) Delete(id string) error {
	err := keyring.Delete(shopKeyringService, id)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
