package reflection

// File is an uploaded file carried inside the request buffer. The root package
// re-exports it as flatql.File.
type File struct {
	Name        string
	ContentType string
	Data        []byte
}
