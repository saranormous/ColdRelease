------------------------------- MODULE Recovery -------------------------------
EXTENDS Naturals

CONSTANTS KitFloor, MaxRelease, MaxRoot, MaxMirrors

VARIABLES trusted, baseline, requested, tried, phase, pending, evidence, receipt

vars == <<trusted, baseline, requested, tried, phase, pending, evidence, receipt>>
Roots == 1..MaxRoot
Releases == 1..MaxRelease
Requests == 0..(MaxRelease + 1)
Digests == {"A", "B"}
Active == {"looking", "staged", "committed"}
Terminal == {"accepted", "stopped"}
Phases == Active \cup Terminal \cup {"idle"}

NoImage == [root |-> 0, release |-> 0, digest |-> "none"]
Images == [root: Roots, release: Releases, digest: Digests]
Checkpoint == [root: Roots, release: Releases \cup {0}, digest: Digests \cup {"none"}]
Evidence == [authenticated: BOOLEAN, matches: BOOLEAN, fresh: BOOLEAN]
NoEvidence == [authenticated |-> FALSE, matches |-> FALSE, fresh |-> FALSE]

Init ==
  /\ trusted = [root |-> 1, release |-> 0, digest |-> "none"]
  /\ baseline = trusted
  /\ requested = 0
  /\ tried = 0
  /\ phase = "idle"
  /\ pending = NoImage
  /\ evidence = NoEvidence
  /\ receipt = NoImage

Begin ==
  /\ phase \in Terminal \cup {"idle"}
  /\ requested' \in Requests
  /\ baseline' = trusted
  /\ tried' = 0
  /\ phase' = "looking"
  /\ pending' = NoImage
  /\ evidence' = NoEvidence
  /\ receipt' = NoImage
  /\ UNCHANGED trusted

Eligible(image, observedRoot, validMetadata, matchingBytes, fresh) ==
  /\ validMetadata /\ matchingBytes /\ fresh
  /\ image.root = observedRoot
  /\ image.release >= KitFloor
  /\ image.release >= requested
  /\ image.release >= trusted.release
  /\ (image.release = trusted.release => image.digest = trusted.digest)

\* observedRoot is the already-authenticated root after repository refresh.
\* validMetadata abstracts authenticated TUF metadata and manifest identity.
\* matchingBytes abstracts the length and digest checks on the staged bytes.
Assess(image, observedRoot, validMetadata, matchingBytes, fresh) ==
  /\ phase = "looking"
  /\ tried < MaxMirrors
  /\ observedRoot >= trusted.root
  /\ trusted' = [trusted EXCEPT !.root = observedRoot]
  /\ tried' = tried + 1
  /\ IF Eligible(image, observedRoot, validMetadata, matchingBytes, fresh)
        THEN /\ pending' = image
             /\ evidence' = [authenticated |-> validMetadata, matches |-> matchingBytes, fresh |-> fresh]
             /\ phase' = "staged"
        ELSE /\ pending' = NoImage
             /\ evidence' = NoEvidence
             /\ phase' = IF tried' = MaxMirrors THEN "stopped" ELSE "looking"
  /\ UNCHANGED <<baseline, requested, receipt>>

ChooseMirror ==
  \E image \in Images, observedRoot \in Roots,
     validMetadata, matchingBytes, fresh \in BOOLEAN :
       Assess(image, observedRoot, validMetadata, matchingBytes, fresh)

Commit ==
  /\ phase = "staged"
  /\ trusted' = pending
  /\ phase' = "committed"
  /\ UNCHANGED <<baseline, requested, tried, pending, evidence, receipt>>

Publish ==
  /\ phase = "committed"
  /\ phase' = "accepted"
  /\ receipt' = pending
  /\ UNCHANGED <<trusted, baseline, requested, tried, pending, evidence>>

LocalFailure ==
  /\ phase \in Active
  /\ phase' = "stopped"
  /\ pending' = NoImage
  /\ evidence' = NoEvidence
  /\ UNCHANGED <<trusted, baseline, requested, tried, receipt>>

Proceed == ChooseMirror \/ Commit \/ Publish \/ LocalFailure
Next == Begin \/ Proceed
Spec == Init /\ [][Next]_vars /\ WF_vars(Proceed)

TypeOK ==
  /\ trusted \in Checkpoint
  /\ baseline \in Checkpoint
  /\ requested \in Requests
  /\ tried \in 0..MaxMirrors
  /\ phase \in Phases
  /\ pending \in Images \cup {NoImage}
  /\ evidence \in Evidence
  /\ receipt \in Images \cup {NoImage}

CheckpointNeverRegresses ==
  [] [ /\ trusted'.root >= trusted.root
       /\ trusted'.release >= trusted.release
       /\ (trusted'.release = trusted.release => trusted'.digest = trusted.digest)
     ]_vars

OnlyCommittedReceipt ==
  IF phase = "accepted"
  THEN /\ receipt = trusted
       /\ receipt = pending
       /\ evidence.authenticated /\ evidence.matches /\ evidence.fresh
       /\ receipt.release >= KitFloor
       /\ receipt.release >= requested
       /\ receipt.release >= baseline.release
       /\ receipt.root >= baseline.root
       /\ (receipt.release = baseline.release => receipt.digest = baseline.digest)
  ELSE receipt = NoImage

BoundedSearch ==
  /\ (phase = "looking" => tried < MaxMirrors)
  /\ (phase \in {"staged", "committed", "accepted"} => tried > 0)

Finishes == (phase \in Active) ~> (phase \in Terminal)

=============================================================================
