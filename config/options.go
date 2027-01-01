package config

// Option changes how settings are loaded.
type Option func(*options)

type options struct {
	defaultsIfMissing bool
	validators        []func() error
}

func newOptions(opts []Option) options {
	var o options

	for _, opt := range opts {
		opt(&o)
	}

	return o
}

// WithDefaultsIfMissing uses the defaults if the file doesn't exist. Required settings are still checked.
func WithDefaultsIfMissing() Option {
	return func(o *options) {
		o.defaultsIfMissing = true
	}
}

// WithValidator adds a check that runs after the settings are loaded. Use it for a check that isn't part of the struct,
// such as one that only one command needs.
func WithValidator(validate func() error) Option {
	return func(o *options) {
		o.validators = append(o.validators, validate)
	}
}
