//go:build !windows

package updater

import "errors"

func runElevatedHelper(helperExe, dst, resultFile string) error {
	return errors.New("la elevación de permisos solo existe en Windows")
}
