## ADDED Requirements

### Requirement: bygroupid lists the direct children
The fake server SHALL answer an inventory query `bygroupid(<id>)` with the managed objects that are direct children of `<id>`: its child assets, child additions and child devices, and not their children, as the platform does. The subtree of `withSourceAssets` of alarms SHALL stay unchanged.

#### Scenario: The tree of the live probe
- **WHEN** group G holds subgroup S, device d1 and addition addG, S holds device d2 and addition addS, d1 has the child device cd, and a test lists `bygroupid(G)`, `bygroupid(S)`, `bygroupid(d1)` and `bygroupid(G) and has(c8y_IsDevice)`
- **THEN** the results are {S, d1, addG}, {d2, addS}, {cd} and {d1}
