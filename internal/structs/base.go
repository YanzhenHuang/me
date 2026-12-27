package structs

// Record 是 Store 可以持久化的通用记录。
type Record interface {
	ID() string
	Marshal() ([]byte, error)
	Time() int64
	DeviceID() string
}
