package billing

import "starterkit/internal/modules/audit"

// Flag is the feature that switches billing off.
const Flag = "billing"

// Category is what records of billing are filed under in the audit log.
const Category audit.Category = "billing"
