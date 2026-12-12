package tracker

// ServiceOption customizes tracker services at construction time.
type ServiceOption func(*serviceOptions)

// serviceOptions holds cross-cutting configuration shared by services.
type serviceOptions struct {
	emailDeliveryEnabled bool
	companies            CompanyLookup
}

// WithEmailDeliveryEnabled allows reminders to use the email channel. Email
// delivery is disabled by default until an email provider is configured.
func WithEmailDeliveryEnabled(enabled bool) ServiceOption {
	return func(options *serviceOptions) {
		options.emailDeliveryEnabled = enabled
	}
}

// WithCompanyLookup lets services confirm that a referenced company belongs to
// the authenticated user before writing a related record.
func WithCompanyLookup(lookup CompanyLookup) ServiceOption {
	return func(options *serviceOptions) {
		options.companies = lookup
	}
}

func newServiceOptions(options []ServiceOption) serviceOptions {
	var config serviceOptions
	for _, option := range options {
		option(&config)
	}

	return config
}
