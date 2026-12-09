package fakeserver

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
)

// membershipState stores who has which role and who is in which group: the
// role references of users and of groups. The members of a group are in
// FakeServer.GroupMembers, guarded by the same mutex.
type membershipState struct {
	mu         sync.Mutex
	userRoles  map[string][]string // user id -> role ids
	groupRoles map[string][]string // group id -> role ids
}

func newMembershipState() *membershipState {
	return &membershipState{
		userRoles:  map[string][]string{},
		groupRoles: map[string][]string{},
	}
}

// duplicateAssignmentStatus is the status of an assignment that exists already
// (a role of a user or a group, a user in a group). It is what the live test
// TestLive_DuplicateAssignments records for the platform.
const duplicateAssignmentStatus = http.StatusConflict

// forgetUser drops the memberships and the role assignments of a deleted user.
func (fs *FakeServer) forgetUser(userID string) {
	fs.memberships.mu.Lock()
	defer fs.memberships.mu.Unlock()
	delete(fs.memberships.userRoles, userID)
	for group, members := range fs.GroupMembers {
		fs.GroupMembers[group] = slices.DeleteFunc(slices.Clone(members), func(m string) bool { return m == userID })
	}
}

// forgetGroup drops the members and the role assignments of a deleted group.
func (fs *FakeServer) forgetGroup(groupID string) {
	fs.memberships.mu.Lock()
	defer fs.memberships.mu.Unlock()
	delete(fs.memberships.groupRoles, groupID)
	delete(fs.GroupMembers, groupID)
}

// writeReferences answers a reference collection ({"references":[{"<key>":{...},
// "self":...}]}) with the stored items, paginated.
func (fs *FakeServer) writeReferences(w http.ResponseWriter, r *http.Request, key string, docs []json.RawMessage, selfOf func(doc json.RawMessage) string) {
	refs := make([]json.RawMessage, 0, len(docs))
	for _, doc := range docs {
		refs = append(refs, marshalJSON(map[string]any{
			key:    doc,
			"self": selfOf(doc),
		}))
	}
	writeJSON(w, http.StatusOK, BuildCollectionResponse(r, fs.URL(), "references", Paginate(r, refs)))
}

// handleRoleReferences serves GET and POST of .../roles of a user or a group:
// only the stored role references are listed, and an assignment is stored.
func (fs *FakeServer) handleRoleReferences(w http.ResponseWriter, r *http.Request, owner string, roles map[string][]string, ownerExists bool) {
	if !ownerExists {
		writeNotFound(w, "user")
		return
	}
	switch r.Method {
	case http.MethodGet:
		fs.memberships.mu.Lock()
		ids := slices.Clone(roles[owner])
		fs.memberships.mu.Unlock()
		docs := make([]json.RawMessage, 0, len(ids))
		for _, id := range ids {
			if doc, ok := fs.UserRoles.Get(id); ok {
				docs = append(docs, doc)
			}
		}
		fs.writeReferences(w, r, "role", docs, func(doc json.RawMessage) string {
			return fs.URL() + r.URL.Path + "/" + getJSONString(doc, "id")
		})

	case http.MethodPost:
		body, _ := readBody(r)
		self := getJSONString(getJSONRaw(body, "role"), "self")
		var role json.RawMessage
		for _, doc := range fs.UserRoles.List() {
			if getJSONString(doc, "self") == self {
				role = doc
				break
			}
		}
		if role == nil {
			writeNotFound(w, "role")
			return
		}
		id := getJSONString(role, "id")
		fs.memberships.mu.Lock()
		if slices.Contains(roles[owner], id) {
			fs.memberships.mu.Unlock()
			writeError(w, duplicateAssignmentStatus, "user/Conflict", "Role "+id+" is already assigned")
			return
		}
		roles[owner] = append(roles[owner], id)
		fs.memberships.mu.Unlock()
		writeJSON(w, http.StatusCreated, marshalJSON(map[string]any{
			"self": fs.URL() + r.URL.Path + "/" + id,
			"role": json.RawMessage(role),
		}))

	default:
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
	}
}

// handleRoleReference serves DELETE .../roles/{role} of a user or a group.
func (fs *FakeServer) handleRoleReference(w http.ResponseWriter, r *http.Request, owner, role string, roles map[string][]string) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "general/methodNotAllowed", "Method not allowed")
		return
	}
	fs.memberships.mu.Lock()
	defer fs.memberships.mu.Unlock()
	i := slices.Index(roles[owner], role)
	if i < 0 {
		writeNotFound(w, "role")
		return
	}
	roles[owner] = slices.Delete(slices.Clone(roles[owner]), i, i+1)
	writeNoContent(w)
}
