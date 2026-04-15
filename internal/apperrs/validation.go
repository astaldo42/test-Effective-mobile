package apperrs

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

func Validation(msg string) error {
	return ValidationError{Message: msg}
}

func Wrap(err error) error {
	if err == nil {
		return nil
	}
	return ValidationError{Message: err.Error()}
}
