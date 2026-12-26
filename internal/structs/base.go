package structs

type Record interface {
	ID() string
	GetBytes() ([]byte, error)
	GetExt() string
}
