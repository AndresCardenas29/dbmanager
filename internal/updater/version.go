// Package updater consulta las releases de GitHub, descarga y verifica el asset del sistema
// y lo aplica. Todo lo que toca el sistema (reemplazar ejecutables, relanzar) está en apply.go.
package updater

import (
	"strconv"
	"strings"
)

type semver struct {
	nums [3]int
	pre  string
}

func parseVersion(v string) (semver, bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexByte(v, '+'); i >= 0 { // metadatos de compilación: se ignoran
		v = v[:i]
	}
	var s semver
	if i := strings.IndexByte(v, '-'); i >= 0 {
		s.pre = v[i+1:]
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 || v == "" {
		return s, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return s, false
		}
		s.nums[i] = n
	}
	return s, true
}

// NormalizeVersion quita espacios y el prefijo "v".
func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	return strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
}

// IsDev indica que la versión no es una versión publicada (compilación local o de desarrollo).
func IsDev(v string) bool {
	s, ok := parseVersion(v)
	return !ok || strings.Contains(strings.ToLower(s.pre), "dev")
}

// Compare devuelve -1, 0 o 1 según a < b, a == b, a > b. Una versión inválida es menor que cualquier válida.
func Compare(a, b string) int {
	sa, oka := parseVersion(a)
	sb, okb := parseVersion(b)
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := 0; i < 3; i++ {
		if sa.nums[i] != sb.nums[i] {
			if sa.nums[i] < sb.nums[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case sa.pre == sb.pre:
		return 0
	case sa.pre == "": // sin prerelease > con prerelease
		return 1
	case sb.pre == "":
		return -1
	case sa.pre < sb.pre:
		return -1
	default:
		return 1
	}
}

// IsNewer indica si latest es mayor que current. Si current es "dev" (o inválida) nunca lo es.
func IsNewer(latest, current string) bool {
	if IsDev(current) {
		return false
	}
	if _, ok := parseVersion(latest); !ok {
		return false
	}
	return Compare(latest, current) > 0
}
