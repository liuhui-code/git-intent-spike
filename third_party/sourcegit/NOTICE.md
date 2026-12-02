# SourceGit reference and adaptation

Source: https://github.com/sourcegit-org/sourcegit

Pinned commit: 197646fd4e4cdd344bc9baa21aaedfbb4de53865 (MIT; LICENSE retained here).

`cmd/git-intent/history_graph.js` is a simplified JavaScript adaptation of the unresolved-parent lane approach in `src/Models/CommitGraph.cs`. It omits Avalonia drawing, highlight modes, color queues and path compression, and emits row segments for SVG. The file-history flow in `cmd/git-intent/history.go` also references `src/Commands/QueryFileHistory.cs`; command construction and NUL parsing are written for this repository and use argument arrays.

Upstream files:
- https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/src/Models/CommitGraph.cs
- https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/src/Commands/QueryFileHistory.cs

No SourceGit binary, Avalonia dependency or complete third-party source tree is included.
