#!/usr/bin/env bash
set -u

task="${1:-all}"
case "$task" in
  01) targeted=(go test ./internal/planner/ -run '^TestRankRoutesPreservesSubmittedOrder$' -count=1) ;;
  02) targeted=(go test ./internal/store/ -run '^TestDuplicateIncidentKeepsMachineReadableCause$' -count=1) ;;
  03) targeted=(go test ./internal/planner/ -run '^TestTrafficObservationStopsWhenRequestIsCanceled$' -count=1) ;;
  04) targeted=(go test ./internal/service/ -run '^TestAssignConvoyWithoutShelterReturnsBusinessError$' -count=1) ;;
  05) targeted=(go test -race ./internal/service/ -run '^TestReserveBatchNeverExceedsAvailableStock$' -count=1) ;;
  all) targeted=(go test ./... -count=1) ;;
  *) echo "unknown task: $task" >&2; exit 2 ;;
esac

targeted_status=0
"${targeted[@]}" || targeted_status=$?
full_status=0
go test ./... -count=1 || full_status=$?
race_status=0
go test -race ./... -count=1 || race_status=$?
build_status=0
go build ./... || build_status=$?
vet_status=0
go vet ./... || vet_status=$?

printf 'RESULT task=%s targeted=%d full=%d race=%d build=%d vet=%d\n' \
  "$task" "$targeted_status" "$full_status" "$race_status" "$build_status" "$vet_status"

if [[ "$targeted_status" -ne 0 || "$full_status" -ne 0 || "$race_status" -ne 0 || "$build_status" -ne 0 || "$vet_status" -ne 0 ]]; then
  exit 1
fi
