//go:build darwin && cgo

package main

import "github.com/keybase/go-keychain"

type macKeychain struct{ service string }

func systemStore() credentials { return macKeychain{"com.vicentereig.orb.cli"} }

const account = "default"

func (k macKeychain) get() (string, error) {
	data, err := keychain.GetGenericPassword(k.service, account, "", "")
	if err != nil {
		return "", errAccess
	}
	defer clear(data)
	return string(data), nil
}

func (k macKeychain) save(key string) error {
	item := keychain.NewGenericPassword(k.service, account, "Orb CLI", []byte(key), "")
	item.SetAccessible(keychain.AccessibleWhenUnlockedThisDeviceOnly)
	err := keychain.AddItem(item)
	if err == keychain.ErrorDuplicateItem {
		query := keychain.NewItem()
		query.SetSecClass(keychain.SecClassGenericPassword)
		query.SetService(k.service)
		query.SetAccount(account)
		update := keychain.NewItem()
		update.SetData([]byte(key))
		err = keychain.UpdateItem(query, update)
	}
	if err != nil {
		return errAccess
	}
	return nil
}

func (k macKeychain) remove() error {
	err := keychain.DeleteGenericPasswordItem(k.service, account)
	if err != nil && err != keychain.ErrorItemNotFound {
		return errAccess
	}
	return nil
}
