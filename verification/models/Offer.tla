------------------------------- MODULE Offer -------------------------------
(* A device offers a folder, and the user accepts, dismisses or ignores it.
   core/session/view.go, requests: the card is what Syncthing reports as pending.
   main.jsx accept, forms.jsx FolderForm; core/session/actions.go addFolder,
   editFolder and members, ignore.

   Mistake picks one planted mistake, "none" for the code as it is. Known holds
   the exceptions that are left on purpose; without its exception, a rule has to
   break. *)
CONSTANTS Mistake, Known

ASSUME Known \subseteq {"OfferChanges", "JustAddedElsewhere"}

VARIABLES
    asks,     \* the device still offers it
    pending,  \* Syncthing has the offer on its list
    card,     \* the window shows it
    form,     \* the form to accept it is open
    member,   \* the folder is in Syncthing: "no" | "ours" | "theirs"
    known,    \* the core has seen that it is
    ignored,  \* the user never wants to be asked again
    replaced, \* history: our form replaced a folder that somebody else added
    empty     \* history: a folder was added that nobody offers any more

vars == <<asks, pending, card, form, member, known, ignored, replaced, empty>>

Init ==
    /\ asks = TRUE /\ pending = FALSE /\ card = FALSE /\ form = FALSE
    /\ member = "no" /\ known = FALSE /\ ignored = FALSE /\ replaced = FALSE
    /\ empty = FALSE

\* The device reconnects and asks again.
Asks ==
    /\ asks /\ member = "no" /\ ~ignored /\ ~pending /\ pending' = TRUE
    /\ UNCHANGED <<asks, card, form, member, known, ignored, replaced, empty>>

\* PendingFoldersChanged and ConfigSaved lead to a load.
StateArrives ==
    /\ card /= pending \/ known /= (member /= "no")
    /\ Mistake = "CardStays" => pending
    /\ Mistake /= "CardNeverComes"
    /\ card' = pending /\ known' = (member /= "no")
    /\ UNCHANGED <<asks, pending, form, member, ignored, replaced, empty>>

Dismiss ==
    /\ card /\ pending' = FALSE
    /\ UNCHANGED <<asks, card, form, member, known, ignored, replaced, empty>>

\* First on the list of those that are ignored, then off the list of offers.
Ignore ==
    /\ card /\ ignored' = (Mistake /= "IgnoreOnlyDismisses") /\ pending' = FALSE
    /\ UNCHANGED <<asks, card, form, member, known, replaced, empty>>

Accept ==
    /\ card /\ ~form /\ form' = TRUE
    /\ UNCHANGED <<asks, pending, card, member, known, ignored, replaced, empty>>

Leave ==
    /\ form /\ form' = FALSE
    /\ UNCHANGED <<asks, pending, card, member, known, ignored, replaced, empty>>

\* addFolder refuses an ID that is in its list: adding would replace it.
Save ==
    /\ form
    /\ IF known /\ Mistake /= "AddsAgain"
       THEN form' = TRUE /\ UNCHANGED <<pending, member, replaced, empty>>
       ELSE /\ form' = FALSE /\ member' = "ours" /\ pending' = FALSE
            /\ replaced' = (replaced \/ (member = "theirs" /\ (known \/ "JustAddedElsewhere" \notin Known)))
            /\ empty' = (empty \/ ~asks)
    /\ UNCHANGED <<asks, card, known, ignored>>

AcceptedElsewhere ==
    /\ member = "no" /\ pending /\ member' = "theirs" /\ pending' = FALSE
    /\ UNCHANGED <<asks, card, form, known, ignored, replaced, empty>>

Withdrawn ==
    /\ asks /\ asks' = FALSE /\ pending' = FALSE
    /\ UNCHANGED <<card, form, member, known, ignored, replaced, empty>>

Next ==
    \/ Asks \/ StateArrives \/ Dismiss \/ Ignore \/ Accept \/ Leave \/ Save
    \/ AcceptedElsewhere \/ Withdrawn

Spec == Init /\ [][Next]_vars /\ WF_vars(Asks) /\ WF_vars(StateArrives)

G2_TheCardGoes == (member /= "no" /\ ~pending) ~> (~card \/ pending)
G2_TheOfferIsSeen == (asks /\ member = "no" /\ ~ignored) ~> (card \/ member /= "no" \/ ~asks \/ ignored)
G5_IgnoredIsForGood == [][ignored => ignored']_vars /\ [][Ignore => ignored']_vars
G5_OnlyWhatIsOffered == ~empty \/ "OfferChanges" \in Known
G10_TheirFolderStays == ~replaced
=============================================================================
