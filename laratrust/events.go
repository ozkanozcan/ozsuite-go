package laratrust

// Holder is who a permission was given to or taken from: a subject or a role.
type Holder struct {
	// Subject is set when the holder is a user.
	Subject *Subject
	// Role is the role key when the holder is a role.
	Role int64
}

// RoleAdded is fired when a role was added to a subject.
type RoleAdded struct {
	Subject Subject
	Role    int64
	Team    *int64
}

// RoleRemoved is fired when a role was removed from a subject.
type RoleRemoved struct {
	Subject Subject
	Role    int64
	Team    *int64
}

// RoleSynced is fired when a subject's roles were synced.
type RoleSynced struct {
	Subject Subject
	Changes SyncChanges
	Team    *int64
}

// PermissionAdded is fired when a permission was given to a subject or a role.
type PermissionAdded struct {
	Holder     Holder
	Permission int64
	Team       *int64
}

// PermissionRemoved is fired when a permission was taken from a subject or a
// role.
type PermissionRemoved struct {
	Holder     Holder
	Permission int64
	Team       *int64
}

// PermissionSynced is fired when a subject's or role's permissions were synced.
type PermissionSynced struct {
	Holder  Holder
	Changes SyncChanges
	Team    *int64
}
