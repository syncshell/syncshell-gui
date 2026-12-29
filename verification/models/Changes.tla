------------------------------ MODULE Changes ------------------------------
(* How the page changes something in Syncthing: a button that acts at once, a
   question with a yes, a form, and the settings, which save in several requests.
   Files are in wails/frontend/src: run in main.jsx, Form in lists.jsx, Question
   in dialogs.jsx, Settings in settings.jsx. core/session/actions.go, Do, gives
   each change 20 seconds.

   Mistake picks one planted mistake, "none" for the code as it is. Those marked
   "was" are how the code really was. Known holds the exceptions that are left on
   purpose; without its exception, a rule has to break. *)
EXTENDS Naturals

CONSTANTS N,          \* requests that the settings save with
          MaxStarts,  \* changes the user may start (bound)
          Mistake, Known

Idle == 9
Exceptions == {"CancelTooLate", "SecondTryTwice", "TypedWhileSaving"}
ASSUME Known \subseteq Exceptions

VARIABLES
    view,      \* "None" | "Question" | "Form" | "Settings"
    chosen,    \* the item the list shows as chosen; data can move it
    asked,     \* the item an open question names
    direct,    \* changes at once or by a yes: how many are on their way
    hit,       \* the item the last yes acted on, 9 before the first
    named,     \* the item its question named
    form,      \* "idle" | "sent" | "landed": the request of a form
    mine,      \* the open form is the one that was sent
    added,     \* how often Syncthing did what the form asks for
    typed,     \* text typed after Save: "no" | "yes" | "lost"
    cancelled, \* the user left the form while it was saving
    part,      \* Idle or how many requests of the settings have landed
    own,       \* the open settings are those that are being saved
    twice,     \* history: one click too many saved a second time
    failed,    \* a request of the settings failed: "no" | "yes" | "said"
    halfway,   \* history: a failure did not say what was saved before
    lost,      \* history: a result that nobody saw
    unasked,   \* history: something was removed without a yes
    ended,     \* history: a question went away without an answer
    starts

vars == <<view, chosen, asked, direct, hit, named, form, mine, added, typed,
          cancelled, part, own, twice, failed, halfway, lost, unasked, ended, starts>>
question == <<asked, hit, named, unasked, ended>>
formVars == <<form, mine, added, typed, cancelled>>
settings == <<part, own, twice, failed, halfway>>

Init ==
    /\ view = "None" /\ chosen = 0 /\ asked = 0 /\ direct = 0 /\ hit = 9
    /\ named = 9 /\ form = "idle" /\ mine = FALSE /\ added = 0 /\ typed = "no"
    /\ cancelled = FALSE /\ part = Idle /\ own = FALSE /\ twice = FALSE /\ failed = "no"
    /\ halfway = FALSE /\ lost = FALSE /\ unasked = FALSE /\ ended = FALSE
    /\ starts = 0

CanStart == starts < MaxStarts /\ starts' = starts + 1

\* New data can take the chosen item away or add one above it.
DataChanges ==
    /\ chosen' = 1 - chosen
    /\ UNCHANGED <<view, direct, question, formVars, settings, lost, starts>>

------------------------------------------------------------------------------
(* main.jsx run: a click acts at once, and an error stays in the notice below
   the page. Several can be on their way, and each brings its own answer. *)

ActAtOnce ==
    /\ view = "None" /\ CanStart /\ direct' = direct + 1
    /\ UNCHANGED <<view, chosen, question, formVars, settings, lost>>

DirectAnswer ==
    /\ direct > 0 /\ direct' = direct - 1
    /\ lost' = (lost \/ Mistake = "ErrorIgnored")
    /\ IF Mistake = "AnyAnswerCloses" /\ view = "Question"
       THEN view' = "None" /\ ended' = TRUE
       ELSE UNCHANGED <<view, ended>>
    /\ UNCHANGED <<chosen, asked, hit, named, unasked, formVars, settings, starts>>

------------------------------------------------------------------------------
(* dialogs.jsx Question: it keeps what it was opened for. A yes closes it first,
   so a second click finds no button any more. *)

Ask ==
    /\ view = "None" /\ view' = "Question" /\ asked' = chosen
    /\ UNCHANGED <<chosen, direct, hit, named, unasked, ended, formVars,
                   settings, lost, starts>>

No ==
    /\ view = "Question" /\ view' = "None"
    /\ UNCHANGED <<chosen, direct, question, formVars, settings, lost, starts>>

Yes ==
    /\ view = "Question" /\ CanStart /\ view' = "None" /\ direct' = direct + 1
    /\ named' = asked
    /\ hit' = IF Mistake = "ActsOnChosen" THEN chosen ELSE asked
    /\ UNCHANGED <<chosen, asked, unasked, ended, formVars, settings, lost>>

RemoveUnasked ==
    /\ Mistake = "NoQuestion" /\ view = "None" /\ CanStart /\ unasked' = TRUE
    /\ direct' = direct + 1
    /\ UNCHANGED <<view, chosen, asked, hit, named, ended, formVars, settings, lost>>

------------------------------------------------------------------------------
(* lists.jsx Form: saving.current refuses a second save. The form closes only
   for its own success, and an error leaves it open, with the notice below. *)

OpenForm ==
    /\ view = "None" /\ form = "idle" /\ added = 0 /\ ~cancelled /\ view' = "Form"
    /\ mine' = FALSE /\ typed' = "no"
    /\ UNCHANGED <<chosen, direct, question, form, added, cancelled, settings,
                   lost, starts>>

SaveForm ==
    /\ view = "Form"
    /\ IF form = "idle" THEN UNCHANGED twice
       ELSE Mistake = "SavesTwice" /\ twice' = TRUE
    /\ CanStart /\ form' = "sent" /\ mine' = TRUE
    /\ UNCHANGED <<view, chosen, direct, question, added, typed, cancelled,
                   part, own, failed, halfway, lost>>

\* Syncthing takes it. The answer is still on its way.
FormLands ==
    /\ form = "sent" /\ form' = "landed" /\ added' = added + 1
    /\ UNCHANGED <<view, chosen, direct, question, mine, typed, cancelled,
                   settings, lost, starts>>

TypeWhileSaving ==
    /\ view = "Form" /\ form /= "idle" /\ typed = "no" /\ typed' = "yes"
    /\ UNCHANGED <<view, chosen, direct, question, form, mine, added, cancelled,
                   settings, lost, starts>>

FormWorks ==
    /\ form = "landed" /\ form' = "idle"
    /\ view' = IF view = "Form" /\ mine THEN "None" ELSE view
    /\ typed' = IF view = "Form" /\ typed = "yes" THEN "lost" ELSE typed
    /\ UNCHANGED <<chosen, direct, question, mine, added, cancelled, settings,
                   lost, starts>>

\* Refused, or no answer in 20 seconds, whether it was taken or not.
FormFails ==
    /\ form /= "idle" /\ form' = "idle"
    /\ UNCHANGED <<view, chosen, direct, question, mine, added, typed, cancelled,
                   settings, lost, starts>>

\* Cancel or Escape, also while it saves.
LeaveForm ==
    /\ view = "Form" /\ view' = "None"
    /\ cancelled' = (cancelled \/ form /= "idle")
    /\ UNCHANGED <<chosen, direct, question, form, mine, added, typed, settings,
                   lost, starts>>

------------------------------------------------------------------------------
(* settings.jsx save: one request after the other, up to the first failure. The
   dialog can be left meanwhile, and another one opened. Left out: saving there,
   too, before the first save has ended. *)

OpenSettings ==
    /\ view = "None" /\ view' = "Settings" /\ own' = FALSE
    /\ UNCHANGED <<chosen, direct, question, formVars, part, twice, failed,
                   halfway, lost, starts>>

SaveSettings ==
    /\ view = "Settings" /\ CanStart
    /\ IF part = Idle THEN UNCHANGED twice
       ELSE own /\ Mistake = "SettingsTwice" /\ twice' = TRUE \* was: no guard
    /\ part' = 0 /\ own' = TRUE /\ failed' = "no"
    /\ UNCHANGED <<view, chosen, direct, question, formVars, halfway, lost>>

PartLands ==
    /\ part \in 0..(N - 1) /\ part' = part + 1
    /\ UNCHANGED <<view, chosen, direct, question, formVars, own, twice, failed,
                   halfway, lost, starts>>

\* The reason is shown in the dialog and in the notice, which outlives it. It
\* names what was saved before.
PartFails ==
    /\ part \in 0..(N - 1) /\ part' = Idle /\ failed' = "said"
    /\ halfway' = (halfway \/ (part > 0 /\ Mistake = "HalfwaySilent")) \* was
    /\ lost' = (lost \/ (~(view = "Settings" /\ own) /\ Mistake = "OnlyInDialog")) \* was
    /\ UNCHANGED <<view, chosen, direct, question, formVars, own, twice, starts>>

SettingsSaved ==
    /\ part = N /\ part' = Idle
    /\ IF view = "Settings" /\ own THEN view' = "None" /\ UNCHANGED ended
       ELSE IF Mistake = "SavedClosesAny" /\ view \in {"Question", "Settings"} \* was
       THEN view' = "None" /\ ended' = TRUE
       ELSE UNCHANGED <<view, ended>>
    /\ UNCHANGED <<chosen, direct, asked, hit, named, unasked, formVars, own,
                   twice, failed, halfway, lost, starts>>

LeaveSettings ==
    /\ view = "Settings" /\ view' = "None"
    /\ UNCHANGED <<chosen, direct, question, formVars, settings, lost, starts>>

------------------------------------------------------------------------------
Next ==
    \/ DataChanges \/ ActAtOnce \/ DirectAnswer \/ Ask \/ No \/ Yes
    \/ RemoveUnasked \/ OpenForm \/ SaveForm \/ FormLands \/ TypeWhileSaving
    \/ FormWorks \/ FormFails \/ LeaveForm \/ OpenSettings \/ SaveSettings
    \/ PartLands \/ PartFails \/ SettingsSaved \/ LeaveSettings

Spec == Init /\ [][Next]_vars

G1_OneSaveAtATime == ~twice
G1_AddedOnce == added < 2 \/ "SecondTryTwice" \in Known
G2_EveryResultIsSeen == ~lost
G3_PartlySavedIsSaid == ~halfway
G3_NothingTypedIsLost == typed /= "lost" \/ "TypedWhileSaving" \in Known
G4_QuestionStays == ~ended
G5_OnlyAfterAYes == ~unasked
G5_HitsWhatWasNamed == hit = named
G6_CancelMeansNothing == ~(cancelled /\ added > 0) \/ "CancelTooLate" \in Known
=============================================================================
