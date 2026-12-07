package authorization

import (
	"context"

	"github.com/Okemwag/rominopage/backend/db/generated/authorizationdb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Visibility is the record filter a permission's scope implies (SPEC §3):
//   - all:  every record in the organization
//   - team: records owned by any member of the caller's teams, or assigned
//     to one of those teams
//   - own:  records owned by the caller
type Visibility struct {
	All           bool
	MembershipIDs []uuid.UUID
	TeamIDs       []uuid.UUID
}

// VisibilityFor computes the filter for permission inside a tenant transaction.
// It returns ErrForbidden when the principal lacks the permission.
func VisibilityFor(ctx context.Context, tx pgx.Tx, p Principal, permission string) (Visibility, error) {
	scope, ok := p.ScopeOf(permission)
	if !ok {
		return Visibility{}, ErrForbidden
	}
	switch scope {
	case ScopeAll:
		return Visibility{All: true}, nil
	case ScopeTeam:
		q := authorizationdb.New(tx)
		members, err := q.ColleagueMembershipIDs(ctx, authorizationdb.ColleagueMembershipIDsParams{OrganizationID: p.OrganizationID, MembershipID: p.MembershipID})
		if err != nil {
			return Visibility{}, err
		}
		teams, err := q.TeamsOfMember(ctx, authorizationdb.TeamsOfMemberParams{OrganizationID: p.OrganizationID, MembershipID: p.MembershipID})
		if err != nil {
			return Visibility{}, err
		}
		return Visibility{MembershipIDs: append(members, p.MembershipID), TeamIDs: teams}, nil
	default:
		return Visibility{MembershipIDs: []uuid.UUID{p.MembershipID}}, nil
	}
}

// Allows reports whether a record with the given owner and team is visible.
func (v Visibility) Allows(owner uuid.NullUUID, team uuid.NullUUID) bool {
	if v.All {
		return true
	}
	if owner.Valid {
		for _, id := range v.MembershipIDs {
			if id == owner.UUID {
				return true
			}
		}
	}
	if team.Valid {
		for _, id := range v.TeamIDs {
			if id == team.UUID {
				return true
			}
		}
	}
	return false
}

// Owners and Teams return non-nil slices for SQL ANY() filters.
func (v Visibility) Owners() []uuid.UUID {
	if v.MembershipIDs == nil {
		return []uuid.UUID{}
	}
	return v.MembershipIDs
}

func (v Visibility) Teams() []uuid.UUID {
	if v.TeamIDs == nil {
		return []uuid.UUID{}
	}
	return v.TeamIDs
}
