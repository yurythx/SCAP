package transport

import apperrors "github.com/yurythx/scap/internal/domain/errors"

func httputilValidation(msg string) error { return apperrors.Validation(msg) }
