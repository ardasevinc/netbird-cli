# Access analysis

`nb analyze access <peer-id>` answers "what can this peer talk to, and what
can talk to it?" from NetBird's configuration.

For the chosen peer it reads the peer's network map, all peers and all
policies, and lists for every peer in the map:

- **can reach**: policy rules that let the chosen peer start traffic to that
  peer, with protocol and ports;
- **reachable from**: rules that let that peer start traffic to the chosen
  peer.

A rule with `bidirectional: false` appears in one direction only.

## What it does not tell you

- It does not send traffic. Firewalls, routing, a peer being offline or a
  posture check failing at runtime can all stop packets that a policy
  allows. The JSON result keeps `observations` empty and marks them
  `unknown` for this reason.
- NetBird's network map is symmetric: if A is in B's map, B is in A's. Being
  in the map means the two peers can set up a tunnel, not that either may
  start a connection. `nb peers network-map <peer-id>` lists the map alone.
- Peers in the map that nb cannot attribute to any policy are listed as
  map-only (`map_only_peer_ids` in JSON).

`nb peers accessible` and `nb analyze reachability` are older commands with
the same data in a less precise form. They still work, keep their JSON
shape, and print a deprecation note.
