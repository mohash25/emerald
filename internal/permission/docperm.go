package permission

import "encoding/json"

// WriteRule grants Write or Delete for all records or only the owner's records.
type WriteRule struct {
	Allowed   bool `json:"allowed"`
	OwnerOnly bool `json:"if_owner"`
}

// A role can have separate level-zero rows for unrestricted and owner-only
// access. Keep both rows so changing Write or Delete preserves other grants.
type rule struct {
	Role      string `json:"role"`
	Level     int    `json:"permlevel"`
	Read      int    `json:"read"`
	Select    int    `json:"select"`
	Create    int    `json:"create"`
	Write     int    `json:"write"`
	Delete    int    `json:"delete"`
	OwnerOnly int    `json:"if_owner"`
}

type roleRows struct {
	regular, owned           rule
	regularIndex, ownedIndex int
}

func findRoleRows(rows []json.RawMessage, role string, level int) (roleRows, error) {
	result := roleRows{regularIndex: -1, ownedIndex: -1}
	for i, row := range rows {
		var candidate rule
		if err := json.Unmarshal(row, &candidate); err != nil {
			return roleRows{}, err
		}
		if candidate.Role != role || candidate.Level != level {
			continue
		}
		if candidate.OwnerOnly == 0 && result.regularIndex < 0 {
			result.regular, result.regularIndex = candidate, i
		}
		if candidate.OwnerOnly != 0 && result.ownedIndex < 0 {
			result.owned, result.ownedIndex = candidate, i
		}
	}
	return result, nil
}

func (rows roleRows) settings(key Settings) Settings {
	if key.Level > 0 {
		key.Read = rows.regular.Read != 0
		key.Write = &WriteRule{Allowed: rows.regular.Write != 0}
		return key
	}
	create := rows.regular.Create != 0
	key.Read, key.Select, key.Create = rows.regular.Read != 0, rows.regular.Select != 0, &create
	key.Write = &WriteRule{Allowed: rows.regular.Write != 0 || rows.owned.Write != 0, OwnerOnly: rows.regular.Write == 0 && rows.owned.Write != 0}
	key.Delete = &WriteRule{Allowed: rows.regular.Delete != 0 || rows.owned.Delete != 0, OwnerOnly: rows.regular.Delete == 0 && rows.owned.Delete != 0}
	return key
}

func (rows roleRows) update(rules []json.RawMessage, key Settings) ([]json.RawMessage, error) {
	regular := map[string]bool{"read": key.Read}
	if key.Level > 0 {
		if key.Write != nil {
			regular["write"] = key.Write.Allowed
		}
		return updateRoleRow(rules, rows.regularIndex, key.Role, key.Level, false, regular)
	}
	regular["select"] = key.Select
	owned := map[string]bool{}
	if key.Create != nil {
		regular["create"] = *key.Create
	}
	if key.Write != nil {
		regular["write"] = key.Write.Allowed && !key.Write.OwnerOnly
		owned["write"] = key.Write.Allowed && key.Write.OwnerOnly
	}
	if key.Delete != nil {
		regular["delete"] = key.Delete.Allowed && !key.Delete.OwnerOnly
		owned["delete"] = key.Delete.Allowed && key.Delete.OwnerOnly
	}
	rules, err := updateRoleRow(rules, rows.regularIndex, key.Role, 0, false, regular)
	if err != nil {
		return nil, err
	}
	if len(owned) > 0 && (rows.ownedIndex >= 0 || owned["write"] || owned["delete"]) {
		return updateRoleRow(rules, rows.ownedIndex, key.Role, 0, true, owned)
	}
	return rules, nil
}

func updateRoleRow(rules []json.RawMessage, index int, role string, level int, ownerOnly bool, flags map[string]bool) ([]json.RawMessage, error) {
	key, _ := json.Marshal(role)
	row := map[string]json.RawMessage{"role": key, "if_owner": permissionBit(ownerOnly)}
	if level > 0 {
		row["permlevel"], _ = json.Marshal(level)
	}
	if index >= 0 {
		if err := json.Unmarshal(rules[index], &row); err != nil {
			return nil, err
		}
	}
	for field, allowed := range flags {
		row[field] = permissionBit(allowed)
	}
	updated, err := json.Marshal(row)
	if err != nil {
		return nil, err
	}
	if index < 0 {
		return append(rules, updated), nil
	}
	rules[index] = updated
	return rules, nil
}

func permissionBit(flag bool) json.RawMessage {
	if flag {
		return json.RawMessage("1")
	}
	return json.RawMessage("0")
}
