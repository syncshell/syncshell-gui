-------------------------------- MODULE Link --------------------------------
(* What the window claims about Syncthing, against what Syncthing is doing.
   Functions are in core/session/session.go. A frozen Syncthing takes requests and
   never answers; a stopped one refuses them at once.

   Mistake picks one planted mistake, "none" for the code as it is. Those marked
   "was" are how the code really was. Known holds the exceptions that are left on
   purpose; without its exception, a rule has to break. *)
EXTENDS Naturals

CONSTANTS Mistake, Known

ASSUME Known \subseteq {"OneReadFailed"}

VARIABLES
    real,     \* "up" | "down" | "frozen"
    link,     \* "connecting" | "online" | "offline": what the window says
    task,     \* "none" | "load" | "follow": what the session is doing
    values,   \* "none" | "names" | "part" | "all": what was read
    shown,    \* the same, as the window has it
    news,     \* something changed that the window does not show yet
    heard,    \* the event of it arrived: "no" | "yes", or it was "lost"
    reload,   \* the timer of the next load runs
    troubles  \* how often Syncthing may still fail (bound)

vars == <<real, link, task, values, shown, news, heard, reload, troubles>>

Init ==
    /\ real \in {"up", "down"} /\ link = "connecting" /\ task = "none"
    /\ values = "none" /\ shown = "none" /\ news = FALSE /\ heard = "no"
    /\ reload = FALSE /\ troubles = 2

------------------------------------------------------------------------------
(* Syncthing *)

Trouble ==
    /\ real = "up" /\ troubles > 0 /\ troubles' = troubles - 1
    /\ real' \in {"down", "frozen"}
    /\ UNCHANGED <<link, task, values, shown, news, heard, reload>>

Recovers ==
    /\ real /= "up" /\ real' = "up"
    /\ UNCHANGED <<link, task, values, shown, news, heard, reload, troubles>>

\* A folder is paused, a file arrives. Its event can be lost: Syncthing keeps
\* only the last ones.
Changes ==
    /\ real = "up" /\ ~news /\ news' = TRUE /\ heard' \in {"no", "lost"}
    /\ UNCHANGED <<real, link, task, values, shown, reload, troubles>>

------------------------------------------------------------------------------
(* Run and follow: cursor first, then load, then events and the heartbeat *)

Connects ==
    /\ task = "none" /\ real = "up" /\ (link /= "offline" \/ Mistake /= "NoRetry")
    /\ task' = "load" /\ values' = "none"
    /\ news' = FALSE /\ heard' = "no" /\ reload' = FALSE
    /\ UNCHANGED <<real, link, shown, troubles>>

NoConnection ==
    /\ task = "none" /\ real /= "up" /\ link' = "offline"
    /\ UNCHANGED <<real, task, values, shown, news, heard, reload, troubles>>

------------------------------------------------------------------------------
(* load: the names, then everything else in steps. What one read misses stays
   "Loading" and is asked again by the next load. *)

ReadNames ==
    /\ task = "load" /\ values = "none" /\ real = "up"
    /\ values' = "names" /\ link' = "online"
    /\ shown' = IF Mistake = "NamesLookKnown" THEN "all" ELSE "names"
    /\ UNCHANGED <<real, task, news, heard, reload, troubles>>

ReadRest ==
    /\ task = "load" /\ values /= "none" /\ real = "up"
    /\ values' \in {"all", "part"} /\ shown' = values' /\ task' = "follow"
    /\ UNCHANGED <<real, link, news, heard, reload, troubles>>

Lost ==
    /\ link' = "offline" /\ task' = "none"
    /\ UNCHANGED <<real, values, shown, news, heard, reload, troubles>>

\* A request that is refused ends the load. The heartbeat goes on beside it.
\* Was: nobody listened to the heartbeat during a load, and each folder waited 20
\* seconds for a frozen Syncthing.
LoadEnds ==
    /\ task = "load" /\ real /= "up"
    /\ ~(Mistake = "DeafWhileLoading" /\ real = "frozen")
    /\ Lost

------------------------------------------------------------------------------
(* follow: events, the heartbeat of 3 seconds, the timer of the next load *)

HeartbeatFails ==
    /\ task = "follow" /\ real /= "up"
    /\ ~(Mistake = "NoHeartbeat" /\ real = "frozen")
    /\ Lost

\* apply either has the new value or asks for a load, and so does a gap.
EventArrives ==
    /\ task = "follow" /\ real = "up" /\ news /\ heard /= "yes"
    /\ ~(Mistake = "GapIgnored" /\ heard = "lost")
    /\ heard' = "yes" /\ reload' = TRUE
    /\ UNCHANGED <<real, link, task, values, shown, news, troubles>>

Reloads ==
    /\ task = "follow" /\ reload /\ reload' = FALSE /\ task' = "load"
    /\ news' = (news /\ heard /= "yes") /\ heard' = IF news' THEN heard ELSE "no"
    /\ UNCHANGED <<real, link, values, shown, troubles>>

------------------------------------------------------------------------------
Next ==
    \/ Trouble \/ Recovers \/ Changes \/ Connects \/ NoConnection \/ ReadNames
    \/ ReadRest \/ LoadEnds \/ HeartbeatFails \/ EventArrives \/ Reloads

Spec ==
    /\ Init /\ [][Next]_vars
    /\ WF_vars(Connects) /\ WF_vars(NoConnection) /\ WF_vars(ReadNames)
    /\ WF_vars(ReadRest) /\ WF_vars(LoadEnds) /\ WF_vars(HeartbeatFails)
    /\ WF_vars(EventArrives) /\ WF_vars(Reloads)

G7_OnlyWhatWasRead == shown = "all" => values /= "names"
G7_ALossIsNoticed == (link = "online" /\ real /= "up") ~> (link /= "online" \/ real = "up")
G7_NewsAreShown == (news /\ link = "online") ~> (~news \/ link /= "online" \/ real /= "up")
G8_KeepsTrying == <>[](real = "up") => <>[](link = "online")
G9_LoadingEnds ==
    \/ "OneReadFailed" \in Known
    \/ (shown = "part") ~> (shown = "all" \/ link /= "online")
=============================================================================
