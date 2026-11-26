# kind end-to-end demo

Push this directory to a git repository, then run `test/e2e-kind/run.sh` with
`REPO_URL` pointing at that repository and `REPO_PATH` pointing at this folder.

The backend must contain a project `demo` with a field `value`; the script
creates it before syncing. The ConfigMap `ans-demo` receives the resolved value.

Without `ans.yaml`, Argo CD renders this application natively and the
placeholder stays literal — that is the marker contract.
