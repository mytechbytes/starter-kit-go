// Package programs says what a team's programs outside the application may be told of, and may call. Whoever keeps
// such records or addresses says so in its description of itself; whoever lets programs in reads it here.
package programs

// Event is something recorded about a team that another system can be told of. Its name is that of the audit log's
// action.
type Event struct {
	Name string
	// Needs is the permission a person must hold in the team to have it sent somewhere.
	Needs string
}

// Offered is what one part of the application opens to programs.
type Offered struct {
	// Events are those another system can be told of, in the order screens show them.
	Events []Event
	// Details are the details of those records that are passed on. Nothing else is: a record may hold names, reasons
	// and other things people wrote, which a receiver can ask the API for if it may.
	Details []string
	// Permissions are those a team's key may be given, and Addresses those it may call, as "METHOD pattern".
	Permissions []string
	Addresses   []string
}

// Join puts what several offer together.
func Join(all ...Offered) Offered {
	var out Offered
	for _, o := range all {
		out.Events = append(out.Events, o.Events...)
		out.Details = append(out.Details, o.Details...)
		out.Permissions = append(out.Permissions, o.Permissions...)
		out.Addresses = append(out.Addresses, o.Addresses...)
	}
	return out
}
