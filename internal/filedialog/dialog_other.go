//go:build !darwin

package filedialog

func RunHelper() (bool, error) { return false, nil }

func (p panel) present(done func(string, error)) {
	done(p.native(nil))
}
