// docs/code/fieldschema.md#typekeygo

package fieldschema

type TypeKey struct {
	PackagePath string
	Name        string
}

func (k TypeKey) String() string {
	return k.PackagePath + "." + k.Name
}
