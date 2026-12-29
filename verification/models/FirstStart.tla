----------------------------- MODULE FirstStart -----------------------------
(* The window offers to start a Syncthing that never ran on this computer.
   core/session/firststart.go: firstStart says what to show, startFirst and
   startSyncthing start it. Run connects as soon as there is a configuration.

   Mistake picks one planted mistake, "none" for the code as it is. *)
EXTENDS Naturals

CONSTANT Mistake

VARIABLES
    installed, \* the program is there
    runs,      \* how many of them were started and still run
    config,    \* it wrote its configuration
    screen,    \* "missing" | "offer" | "starting" | "failed" | "offline" | "connected"
    clicked,   \* the user asked for it
    elsewhere, \* it was started in another way
    tries      \* clicks (bound)

vars == <<installed, runs, config, screen, clicked, elsewhere, tries>>

Init ==
    /\ installed \in BOOLEAN /\ runs = 0 /\ config = FALSE /\ clicked = FALSE
    /\ screen = IF installed THEN "offer" ELSE "missing"
    /\ elsewhere = FALSE /\ tries = 0

Installs ==
    /\ ~installed /\ installed' = TRUE /\ screen' = "offer"
    /\ UNCHANGED <<runs, config, clicked, elsewhere, tries>>

\* s.started refuses a second click.
Click ==
    /\ screen \in {"offer", "failed"} \cup (IF Mistake = "StartsTwice" THEN {"starting"} ELSE {})
    /\ tries < 3 /\ tries' = tries + 1 /\ clicked' = TRUE /\ screen' = "starting"
    /\ runs' = runs + 1
    /\ UNCHANGED <<installed, config, elsewhere>>

StartsItself ==
    /\ Mistake = "StartsItself" /\ screen = "offer" /\ runs' = 1 /\ screen' = "starting"
    /\ UNCHANGED <<installed, config, clicked, elsewhere, tries>>

\* The service refuses, or the program ends within 2 seconds.
Ends ==
    /\ screen = "starting" /\ runs > 0 /\ ~config /\ runs' = 0
    /\ screen' = "failed"
    /\ UNCHANGED <<installed, config, clicked, elsewhere, tries>>

Writes ==
    /\ runs > 0 /\ ~config /\ config' = TRUE
    /\ UNCHANGED <<installed, runs, screen, clicked, elsewhere, tries>>

Connects ==
    /\ config /\ screen /= "connected" /\ screen' = "connected"
    /\ ~(Mistake = "GivesUp" /\ screen = "offline")
    /\ UNCHANGED <<installed, runs, config, clicked, elsewhere, tries>>

\* 30 seconds without an answer.
TimeIsUp ==
    /\ screen = "starting" /\ Mistake /= "WaitsForEver" /\ runs' = 0
    /\ screen' = IF config THEN "offline" ELSE "failed"
    /\ UNCHANGED <<installed, config, clicked, elsewhere, tries>>

StartedElsewhere ==
    /\ installed /\ ~config /\ runs = 0 /\ config' = TRUE /\ elsewhere' = TRUE
    /\ UNCHANGED <<installed, runs, screen, clicked, tries>>

Next ==
    \/ Installs \/ Click \/ StartsItself \/ Ends \/ Writes \/ Connects
    \/ TimeIsUp \/ StartedElsewhere

Spec == Init /\ [][Next]_vars /\ WF_vars(Connects) /\ WF_vars(TimeIsUp)

G1_StartedOnce == runs < 2
G5_OnlyAfterAClick == runs > 0 => clicked
G7_RunningMeansConnected == config ~> (screen = "connected")
G9_StartingEnds == (screen = "starting") ~> (screen /= "starting")
=============================================================================
