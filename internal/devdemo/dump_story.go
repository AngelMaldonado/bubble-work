package devdemo

// The story Dump: the Dump of the team behind Ruta, a web and mobile app for
// small field-service businesses in Mexico (plumbers, AC technicians,
// cleaning crews, pest control): work orders, crew scheduling, quotes, CFDI
// invoices, WhatsApp notices to their customers, and payments. Eight people
// build it; their customers write to them by WhatsApp.
//
// Labelled as the Dumper would leave it, the set tells a story crafting can
// read: three loud themes (invoices that fail to stamp, the technician app
// losing work orders without signal, WhatsApp reminders that never arrive)
// full of fresh bugs repeated by many customers; medium themes that are real
// projects (a drag-and-drop calendar, quotes, payments, photos, recurring
// visits, an AI dispatcher); weak and old themes (inventory, permissions, ops
// chores, new countries) that faded; two themes a lead pinned (the homeowner
// marketplace dream and a new business's first week) that survive through the
// pin; unthemed notes said several times, singletons that never become a
// card, notes the Dumper has not read, and two ideas in the global bucket.

var storyThemes = []demoTheme{
	{key: "cfdi", label: "Invoices that fail to stamp (CFDI)", summary: "CFDI invoices rejected by the PAC, cancellations and payment complements."},
	{key: "offline", label: "Technician app without signal", summary: "Work orders, photos and signatures lost when technicians have no signal."},
	{key: "whatsapp", label: "WhatsApp reminders to customers", summary: "Appointment reminders and notices that do not reach the end customer."},
	{key: "calendar", label: "Scheduling and the crew calendar", summary: "Booking crews, seeing the week, and the drag-and-drop calendar people want."},
	{key: "quotes", label: "Quotes and approvals", summary: "Sending quotes, getting them approved and turning them into work."},
	{key: "payments", label: "Getting paid", summary: "Payment links, transfers matched to invoices and charging on site."},
	{key: "photos", label: "Photos, signatures and evidence", summary: "Before and after photos, signatures and checklists that prove the job."},
	{key: "recurring", label: "Recurring services and contracts", summary: "Monthly visits and yearly contracts that should schedule themselves."},
	{key: "dispatch", label: "AI dispatcher", summary: "Letting the app plan the day: routes, who goes where and how long it takes."},
	{key: "reports", label: "Reports for owners", summary: "What the business owner wants to know at the end of the week."},
	{key: "inventory", label: "Parts and inventory", summary: "Parts used on each job and what is left in the van."},
	{key: "permissions", label: "Roles and permissions", summary: "Who in a customer's business sees prices, invoices and other crews."},
	{key: "ops", label: "Tech debt and ops", summary: "Upgrades, backups, builds and the noise that slows the team down."},
	{key: "onboarding", label: "A new business's first week", summary: "What a plumber or a cleaning crew meets the day they sign up.", pinned: true, human: true},
	{key: "marketplace", label: "Marketplace for homeowners", summary: "Homeowners finding and booking technicians directly, through Ruta.", pinned: true, human: true},
	{key: "countries", label: "New countries", summary: "Taking Ruta beyond Mexico: Colombia, Central America, the border."},
}

var storyItems = []demoItem{
	// Invoices that fail to stamp: the loudest signal of the cycle.
	{key: "s-cfdi-1", theme: "cfdi", kind: "bug", note: "Invoices fail to stamp: the PAC answers CFDI40147 since Monday", body: "At least 9 businesses hit it. They cannot invoice, so they cannot charge.", from: "Claudia · Climas del Norte (+52 81 5550 1201) · WhatsApp"},
	{key: "s-cfdi-1r1", theme: "cfdi", kind: "bug", note: "cant stamp invoices, error 40147", repeatOf: "s-cfdi-1", from: "Héctor · Plomería Hernández · WhatsApp"},
	{key: "s-cfdi-1r2", theme: "cfdi", kind: "bug", note: "Fumigaciones Ávila says every invoice since Monday is rejected", repeatOf: "s-cfdi-1"},
	{key: "s-cfdi-1r3", theme: "cfdi", kind: "bug", note: "stamping broken again for a customer in Monterrey", repeatOf: "s-cfdi-1"},
	{key: "s-cfdi-1r4", theme: "cfdi", kind: "bug", note: "Invoice rejected by the SAT, they have 12 waiting", body: "> 🎙️ Hi, it's Rosa from Limpieza Brillante. None of my invoices go out, it says rejected and some number, and I have twelve clients waiting for their invoice so they can pay me, please help.", repeatOf: "s-cfdi-1", from: "Rosa · Limpieza Brillante (+52 33 5550 4410) · WhatsApp"},
	{key: "s-cfdi-1r5", theme: "cfdi", kind: "bug", note: "PAC rejecting invoices with 40147, 3 more tickets today", repeatOf: "s-cfdi-1", weeks: 1},
	{key: "s-cfdi-1r6", theme: "cfdi", kind: "bug", note: "invoice won't stamp", repeatOf: "s-cfdi-1", from: "Don Memo · Refrigeración Garza · WhatsApp"},
	{key: "s-cfdi-2", theme: "cfdi", kind: "bug", note: "Cancelling an invoice does not send the cancellation reason", body: "Since the SAT made the reason mandatory, cancellations stay pending forever.", weeks: 1},
	{key: "s-cfdi-2r1", theme: "cfdi", kind: "bug", note: "cancellation stuck in 'pending' for two weeks", repeatOf: "s-cfdi-2", from: "Martín · Climas Martín · WhatsApp"},
	{key: "s-cfdi-2r2", theme: "cfdi", kind: "bug", note: "can't cancel invoices properly, accountant is angry", repeatOf: "s-cfdi-2"},
	{key: "s-cfdi-3", theme: "cfdi", kind: "request", note: "Payment complement (REP) when the customer pays in parts", body: "AC installs are paid 50/50. Today they make the complement by hand in the SAT portal.", weeks: 2},
	{key: "s-cfdi-3r1", theme: "cfdi", kind: "request", note: "need the complemento de pago for partial payments", repeatOf: "s-cfdi-3", weeks: 1},
	{key: "s-cfdi-3r2", theme: "cfdi", kind: "request", note: "Partial payments: can Ruta issue the REP?", repeatOf: "s-cfdi-3", from: "Lucía · Aires del Bajío · WhatsApp"},
	{key: "s-cfdi-3r3", theme: "cfdi", kind: "request", note: "payment complements, asked again", repeatOf: "s-cfdi-3"},
	{key: "s-cfdi-4", theme: "cfdi", kind: "bug", note: "Invoice to 'público en general' rejected when the customer has no RFC", weeks: 1},
	{key: "s-cfdi-5", theme: "cfdi", kind: "question", note: "do we need the new régimen fiscal catalogue before January?", weeks: 3},
	{key: "s-cfdi-6", theme: "cfdi", kind: "chore", note: "Renew the PAC certificate, it expires in January", weeks: 2},

	// The technician app without signal.
	{key: "s-off-1", theme: "offline", kind: "bug", note: "Work order disappears when the tech closes it without signal", body: "> 🎙️ Look, my guy finishes the job in a basement, he closes the order, signature and everything, and when he comes out the order is open again and the signature is gone. It has happened to me like four times this week."},
	{key: "s-off-1r1", theme: "offline", kind: "bug", note: "closed orders reopen by themselves, signature lost", repeatOf: "s-off-1", from: "Javier · Plagas Fuera (+52 55 5550 7788) · WhatsApp"},
	{key: "s-off-1r2", theme: "offline", kind: "bug", note: "Tech lost a finished order in a parking lot with no signal", repeatOf: "s-off-1"},
	{key: "s-off-1r3", theme: "offline", kind: "bug", note: "orders lost again, 2 today", repeatOf: "s-off-1", from: "Héctor · Plomería Hernández · WhatsApp"},
	{key: "s-off-1r4", theme: "offline", kind: "bug", note: "The order didn't save, the client signed and it's gone", repeatOf: "s-off-1", weeks: 1},
	{key: "s-off-1r5", theme: "offline", kind: "bug", note: "lost work orders without signal, Tijuana crew", repeatOf: "s-off-1"},
	{key: "s-off-2", theme: "offline", kind: "request", note: "A real offline mode for technicians: the whole day downloaded in the morning", body: "Most of the pest control and AC jobs are in basements, rooftops and ranches. This is a multi-week project.", weeks: 3},
	{key: "s-off-2r1", theme: "offline", kind: "request", note: "can the app work without internet?", repeatOf: "s-off-2", from: "Sandra · Fumigaciones Ávila · WhatsApp"},
	{key: "s-off-2r2", theme: "offline", kind: "request", note: "offline mode, the techs in the sierra have no data at all", repeatOf: "s-off-2", weeks: 1},
	{key: "s-off-2r3", theme: "offline", kind: "request", note: "Download the day's orders before leaving the shop", repeatOf: "s-off-2"},
	{key: "s-off-2r4", theme: "offline", kind: "request", note: "Asked for offline again at the demo with Grupo Limpio", repeatOf: "s-off-2"},
	{key: "s-off-3", theme: "offline", kind: "bug", note: "Photos upload twice when the signal comes back", weeks: 1},
	{key: "s-off-3r1", theme: "offline", kind: "bug", note: "duplicated photos on every order from yesterday", repeatOf: "s-off-3", from: "Javier · Plagas Fuera · WhatsApp"},
	{key: "s-off-4", theme: "offline", kind: "bug", note: "App logs the tech out when the token expires offline", body: "He has to log back in with signal, and anything unsaved is lost.", weeks: 2},
	{key: "s-off-5", theme: "offline", kind: "idea", note: "a 'pending sync' badge so the tech knows what hasn't gone up yet", weeks: 3},

	// WhatsApp reminders to customers.
	{key: "s-wa-1", theme: "whatsapp", kind: "bug", note: "Appointment reminders stopped arriving on Tuesday", body: "End customers do not show up or do not open the door. One crew lost 3 visits on Wednesday.", from: "Claudia · Climas del Norte (+52 81 5550 1201) · WhatsApp"},
	{key: "s-wa-1r1", theme: "whatsapp", kind: "bug", note: "my clients aren't getting the reminder", repeatOf: "s-wa-1", from: "Rosa · Limpieza Brillante · WhatsApp"},
	{key: "s-wa-1r2", theme: "whatsapp", kind: "bug", note: "No reminders since Tuesday, client wasn't home", body: "> 🎙️ Hey guys, the reminders aren't going out, the lady wasn't home because nobody told her we were coming, and that's a wasted trip across the city for my crew.", repeatOf: "s-wa-1", from: "Martín · Climas Martín (+52 55 5550 3321) · WhatsApp"},
	{key: "s-wa-1r3", theme: "whatsapp", kind: "bug", note: "WhatsApp reminders failing silently, nothing in the log", repeatOf: "s-wa-1"},
	{key: "s-wa-1r4", theme: "whatsapp", kind: "bug", note: "reminders not sent for tomorrow's visits", repeatOf: "s-wa-1", weeks: 1},
	{key: "s-wa-1r5", theme: "whatsapp", kind: "bug", note: "Plomería Hernández: zero reminders this week", repeatOf: "s-wa-1"},
	{key: "s-wa-1r6", theme: "whatsapp", kind: "bug", note: "reminders broken?", repeatOf: "s-wa-1", from: "Sandra · Fumigaciones Ávila · WhatsApp"},
	{key: "s-wa-2", theme: "whatsapp", kind: "request", note: "Let the customer confirm or reschedule by replying to the reminder", body: "Today the office calls each customer the day before. Two hours a day for a 6-crew business.", weeks: 2},
	{key: "s-wa-2r1", theme: "whatsapp", kind: "request", note: "client should be able to answer 1 to confirm, 2 to change the date", repeatOf: "s-wa-2", weeks: 1},
	{key: "s-wa-2r2", theme: "whatsapp", kind: "request", note: "reschedule from WhatsApp, please", repeatOf: "s-wa-2", from: "Lucía · Aires del Bajío · WhatsApp"},
	{key: "s-wa-2r3", theme: "whatsapp", kind: "request", note: "Confirm button in the reminder message", repeatOf: "s-wa-2"},
	{key: "s-wa-3", theme: "whatsapp", kind: "bug", note: "Meta rejected the 'visit finished' template, it falls back to SMS", weeks: 1},
	{key: "s-wa-4", theme: "whatsapp", kind: "request", note: "Send 'your technician is on the way' with a live ETA", weeks: 2},
	{key: "s-wa-4r1", theme: "whatsapp", kind: "request", note: "on-my-way message with the tech's photo and arrival time", repeatOf: "s-wa-4", weeks: 1},
	{key: "s-wa-4r2", theme: "whatsapp", kind: "request", note: "clients want to know when the tech arrives", repeatOf: "s-wa-4", from: "Don Memo · Refrigeración Garza · WhatsApp"},
	{key: "s-wa-5", theme: "whatsapp", kind: "question", note: "Who pays the WhatsApp conversation fees, us or the customer?", weeks: 4},

	// Scheduling and the crew calendar.
	{key: "s-cal-1", theme: "calendar", kind: "request", note: "Rebuild scheduling as a drag-and-drop calendar", body: "> 🎙️ What I really want is to see my four crews in columns and just drag the job from one to the other when someone calls in sick, like a calendar, not this list.", from: "Lucía · Aires del Bajío (+52 47 5550 9012) · WhatsApp", weeks: 4},
	{key: "s-cal-1r1", theme: "calendar", kind: "request", note: "drag jobs between crews on a calendar", repeatOf: "s-cal-1", weeks: 2},
	{key: "s-cal-1r2", theme: "calendar", kind: "request", note: "The schedule as a calendar, like Google Calendar", repeatOf: "s-cal-1", weeks: 1},
	{key: "s-cal-1r3", theme: "calendar", kind: "request", note: "calendar view by crew, asked in the Puebla demo", repeatOf: "s-cal-1"},
	{key: "s-cal-2", theme: "calendar", kind: "bug", note: "Two jobs booked for the same crew at the same hour, no warning", weeks: 2},
	{key: "s-cal-2r1", theme: "calendar", kind: "bug", note: "double booking happened again", repeatOf: "s-cal-2", from: "Javier · Plagas Fuera · WhatsApp", weeks: 1},
	{key: "s-cal-3", theme: "calendar", kind: "request", note: "See the whole week per crew on one screen", weeks: 4},
	{key: "s-cal-4", theme: "calendar", kind: "idea", note: "block vacation and sick days so nobody books a crew that is off", weeks: 5},

	// Quotes and approvals.
	{key: "s-q-1", theme: "quotes", kind: "request", note: "Customer approves the quote from a link, with a signature", body: "Quotes go out as PDFs by WhatsApp and the approval is a 'va' in the chat. Disputes later.", weeks: 1},
	{key: "s-q-1r1", theme: "quotes", kind: "request", note: "approve quote online", repeatOf: "s-q-1", from: "Martín · Climas Martín · WhatsApp"},
	{key: "s-q-1r2", theme: "quotes", kind: "request", note: "Quote approval with signature, Grupo Limpio asked again", repeatOf: "s-q-1", weeks: 3},
	{key: "s-q-2", theme: "quotes", kind: "bug", note: "Quote PDF cuts long descriptions at the bottom of the page", weeks: 3},
	{key: "s-q-3", theme: "quotes", kind: "request", note: "Turn an approved quote into a work order in one click", weeks: 3},
	{key: "s-q-3r1", theme: "quotes", kind: "request", note: "they retype the whole quote into the order", repeatOf: "s-q-3", weeks: 2},
	{key: "s-q-4", theme: "quotes", kind: "idea", note: "a price book with standard services (install mini split, fumigate 100 m2)", weeks: 4},
	{key: "s-q-5", theme: "quotes", kind: "question", note: "Should quotes expire after 15 days?", weeks: 8},

	// Getting paid.
	{key: "s-pay-1", theme: "payments", kind: "request", note: "Payment link inside the WhatsApp that carries the invoice", body: "> 🎙️ The thing is people pay faster if they can just tap and pay with card right there in the message, otherwise I'm chasing them for two weeks for a transfer.", from: "Rosa · Limpieza Brillante (+52 33 5550 4410) · WhatsApp", weeks: 3},
	{key: "s-pay-1r1", theme: "payments", kind: "request", note: "pay by card from the invoice message", repeatOf: "s-pay-1", weeks: 2},
	{key: "s-pay-1r2", theme: "payments", kind: "request", note: "Payment links, Climas del Norte would pay more for it", repeatOf: "s-pay-1", weeks: 1},
	{key: "s-pay-1r3", theme: "payments", kind: "request", note: "link to pay", repeatOf: "s-pay-1", from: "Don Memo · Refrigeración Garza · WhatsApp"},
	{key: "s-pay-2", theme: "payments", kind: "bug", note: "SPEI transfers are not matched to their invoice", body: "The reference is cut to 7 digits, so the match fails for every invoice above 9,999,999.", weeks: 2},
	{key: "s-pay-2r1", theme: "payments", kind: "bug", note: "transfers show as unpaid even though they paid", repeatOf: "s-pay-2", weeks: 2},
	{key: "s-pay-3", theme: "payments", kind: "request", note: "The tech charges the card on site with a terminal", weeks: 3},
	{key: "s-pay-4", theme: "payments", kind: "chore", note: "update the payments SDK, the old one is deprecated in March", weeks: 5},

	// Photos, signatures and evidence.
	{key: "s-ph-1", theme: "photos", kind: "request", note: "Before and after photos in the report the customer gets", weeks: 2},
	{key: "s-ph-1r1", theme: "photos", kind: "request", note: "send the before/after photos to the client automatically", repeatOf: "s-ph-1", weeks: 1},
	{key: "s-ph-1r2", theme: "photos", kind: "request", note: "property managers want photos as proof of the cleaning", repeatOf: "s-ph-1", from: "Rosa · Limpieza Brillante · WhatsApp"},
	{key: "s-ph-2", theme: "photos", kind: "bug", note: "Signature pad lags on cheap Android phones, signatures look like scribbles"},
	{key: "s-ph-2r1", theme: "photos", kind: "bug", note: "signatures come out broken on the Moto", repeatOf: "s-ph-2", from: "Javier · Plagas Fuera · WhatsApp"},
	{key: "s-ph-3", theme: "photos", kind: "idea", note: "A checklist per service type: pest control needs product, dose and areas", weeks: 4},
	{key: "s-ph-4", theme: "photos", kind: "chore", note: "Move old photos to cheaper storage, the bucket grows 40 GB a month", weeks: 9},

	// Recurring services and contracts.
	{key: "s-rec-1", theme: "recurring", kind: "request", note: "Monthly visits that create their own work orders", body: "Pest control customers have 60+ monthly contracts and create each order by hand.", weeks: 5},
	{key: "s-rec-1r1", theme: "recurring", kind: "request", note: "recurring orders every month for the same client", repeatOf: "s-rec-1", weeks: 4},
	{key: "s-rec-1r2", theme: "recurring", kind: "request", note: "Schedule repeating services", repeatOf: "s-rec-1", from: "Sandra · Fumigaciones Ávila · WhatsApp", weeks: 3},
	{key: "s-rec-2", theme: "recurring", kind: "bug", note: "The few recurring orders we do support skip February", weeks: 4},
	{key: "s-rec-3", theme: "recurring", kind: "request", note: "A yearly contract with N visits and one price", weeks: 5},
	{key: "s-rec-4", theme: "recurring", kind: "question", note: "Do we invoice recurring services monthly or per visit?", weeks: 7},

	// AI dispatcher: a dream.
	{key: "s-ai-1", theme: "dispatch", kind: "idea", note: "An AI dispatcher that plans the day's routes for every crew", body: "Owners spend the first hour of the day on WhatsApp moving jobs around. Long shot, but it is the product.", weeks: 1},
	{key: "s-ai-1r1", theme: "dispatch", kind: "idea", note: "auto-plan routes for tomorrow", repeatOf: "s-ai-1", weeks: 1},
	{key: "s-ai-1r2", theme: "dispatch", kind: "idea", note: "What if Ruta told each crew where to go next?", repeatOf: "s-ai-1"},
	{key: "s-ai-2", theme: "dispatch", kind: "idea", note: "Suggest which technician by skill and distance when a job comes in", weeks: 2},
	{key: "s-ai-3", theme: "dispatch", kind: "request", note: "Customer asks if the app can tell him the best order to visit", body: "> 🎙️ Listen, can the app tell my guys in which order to do the visits? Because they zigzag all over Guadalajara and I'm paying the gas.", from: "Don Memo · Refrigeración Garza (+52 33 5550 6677) · WhatsApp"},
	{key: "s-ai-4", theme: "dispatch", kind: "idea", note: "estimate how long a job takes from past jobs of the same type", weeks: 4},
	{key: "s-ai-5", theme: "dispatch", kind: "question", note: "How much would a routing API cost us per month at 300 businesses?", weeks: 3},

	// Reports for owners.
	{key: "s-rep-1", theme: "reports", kind: "request", note: "Revenue per technician per month", weeks: 4},
	{key: "s-rep-1r1", theme: "reports", kind: "request", note: "owner wants to know which tech sells more", repeatOf: "s-rep-1", weeks: 3},
	{key: "s-rep-2", theme: "reports", kind: "request", note: "Export the month to Excel for the accountant", weeks: 5},
	{key: "s-rep-3", theme: "reports", kind: "idea", note: "a weekly summary to the owner by WhatsApp on Monday morning", weeks: 4},
	{key: "s-rep-4", theme: "reports", kind: "chore", note: "Rewrite the monthly report query, it takes 40 s", weeks: 10},

	// Parts and inventory: old and quiet.
	{key: "s-inv-1", theme: "inventory", kind: "request", note: "Track the parts used on each work order", weeks: 9},
	{key: "s-inv-1r1", theme: "inventory", kind: "request", note: "how much copper pipe went into each job", repeatOf: "s-inv-1", weeks: 8},
	{key: "s-inv-2", theme: "inventory", kind: "idea", note: "low stock alert per van", weeks: 12},
	{key: "s-inv-3", theme: "inventory", kind: "question", note: "Do customers keep inventory per van or per warehouse?", weeks: 14},

	// Roles and permissions: old and quiet.
	{key: "s-perm-1", theme: "permissions", kind: "question", note: "Can we hide prices from the technicians?", weeks: 7},
	{key: "s-perm-2", theme: "permissions", kind: "request", note: "A role for the office assistant: schedule, but no invoices", weeks: 9},
	{key: "s-perm-3", theme: "permissions", kind: "chore", note: "Permissions are checked in the UI only on the reports page", weeks: 11},

	// Tech debt and ops.
	{key: "s-ops-1", theme: "ops", kind: "chore", note: "Upgrade Postgres 14 to 16", weeks: 3},
	{key: "s-ops-2", theme: "ops", kind: "chore", note: "We have never tested restoring a backup", body: "Nightly dumps exist; nobody has restored one since the move to the new VPS.", weeks: 2},
	{key: "s-ops-3", theme: "ops", kind: "chore", note: "sentry is 90% noise from the old Android build", weeks: 6},
	{key: "s-ops-4", theme: "ops", kind: "chore", note: "CI takes 25 minutes, people skip it", weeks: 7},
	{key: "s-ops-5", theme: "ops", kind: "question", note: "Do we move off the VPS before the busy season?", weeks: 8},
	{key: "s-ops-6", theme: "ops", kind: "chore", note: "Android app targets an old SDK, Play Store deadline in December"},
	{key: "s-ops-6r1", theme: "ops", kind: "chore", note: "play store warning about target sdk again", repeatOf: "s-ops-6"},

	// A new business's first week: pinned by a lead, mostly old.
	{key: "s-onb-1", theme: "onboarding", kind: "idea", note: "Import customers and addresses from their Excel on day one", weeks: 12},
	{key: "s-onb-1r1", theme: "onboarding", kind: "idea", note: "they all arrive with an Excel of clients", repeatOf: "s-onb-1", weeks: 10},
	{key: "s-onb-2", theme: "onboarding", kind: "request", note: "Sample work orders so a new account is not empty", weeks: 9},
	{key: "s-onb-3", theme: "onboarding", kind: "question", note: "How many businesses never create a second work order?", weeks: 15},
	{key: "s-onb-4", theme: "onboarding", kind: "idea", note: "book the onboarding call by WhatsApp from the sign-up screen", weeks: 4},

	// Marketplace for homeowners: old dreams, kept by the pin.
	{key: "s-mkt-1", theme: "marketplace", kind: "idea", note: "A marketplace where homeowners book technicians directly", body: "We already have 300 businesses with schedules and prices. The other side of the market is the dream.", weeks: 16},
	{key: "s-mkt-1r1", theme: "marketplace", kind: "idea", note: "homeowners booking our customers' crews from an app", repeatOf: "s-mkt-1", weeks: 12},
	{key: "s-mkt-1r2", theme: "marketplace", kind: "idea", note: "the marketplace idea came up again at the offsite", repeatOf: "s-mkt-1", weeks: 8},
	{key: "s-mkt-2", theme: "marketplace", kind: "idea", note: "public ratings for technicians", weeks: 14},
	{key: "s-mkt-3", theme: "marketplace", kind: "request", note: "Customer would pay a commission if we send him clients", body: "> 🎙️ Honestly, if you guys send me clients I'll give you a cut, ten percent, whatever, I have two crews sitting idle on Tuesdays.", from: "Héctor · Plomería Hernández (+52 55 5550 2468) · WhatsApp", weeks: 10},
	{key: "s-mkt-4", theme: "marketplace", kind: "question", note: "Who is liable if a marketplace technician breaks something?", weeks: 18},
	{key: "s-mkt-5", theme: "marketplace", kind: "idea", note: "a homeowner app with the service history of their house", weeks: 4},

	// New countries: a dream that faded.
	{key: "s-ctry-1", theme: "countries", kind: "idea", note: "Expand to Colombia: same trades, same WhatsApp habit", weeks: 5},
	{key: "s-ctry-1r1", theme: "countries", kind: "idea", note: "colombia? Bogotá has tons of AC and cleaning crews", repeatOf: "s-ctry-1", weeks: 5},
	{key: "s-ctry-2", theme: "countries", kind: "request", note: "A business in Guatemala wants Ruta, needs FEL invoices", from: "Óscar · Servicios Técnicos Chapín · WhatsApp", weeks: 5},
	{key: "s-ctry-3", theme: "countries", kind: "question", note: "How much of the code assumes Mexico (CFDI, +52, MXN)?", weeks: 7},
	{key: "s-ctry-4", theme: "countries", kind: "idea", note: "English version for businesses on the US side of the border", weeks: 11},
	{key: "s-ctry-5", theme: "countries", kind: "chore", note: "currency is hardcoded as MXN in 40 places", weeks: 13},

	// Unthemed, said more than once: each becomes a card of its own.
	{key: "s-u-1", kind: "bug", note: "Login code by SMS never arrives on some Telcel numbers", body: "New technicians cannot get into the app on their first day.", weeks: 1},
	{key: "s-u-1r1", kind: "bug", note: "my new tech never got the SMS code", repeatOf: "s-u-1", from: "Martín · Climas Martín · WhatsApp"},
	{key: "s-u-1r2", kind: "bug", note: "SMS code not arriving, Telcel again", repeatOf: "s-u-1"},
	{key: "s-u-1r3", kind: "bug", note: "can't log in, no code", repeatOf: "s-u-1", from: "Sandra · Fumigaciones Ávila · WhatsApp"},
	{key: "s-u-2", kind: "request", note: "Their own logo and name on the messages their customers get", weeks: 2},
	{key: "s-u-2r1", kind: "request", note: "can the WhatsApp say Climas del Norte instead of Ruta?", repeatOf: "s-u-2", from: "Claudia · Climas del Norte · WhatsApp", weeks: 1},
	{key: "s-u-2r2", kind: "request", note: "white label the customer messages", repeatOf: "s-u-2"},
	{key: "s-u-3", kind: "bug", note: "Address autocomplete drops the pin in the wrong colonia", weeks: 3},
	{key: "s-u-3r1", kind: "bug", note: "tech went to the wrong address, the map pin was off by 2 km", repeatOf: "s-u-3", weeks: 1},
	{key: "s-u-3r2", kind: "bug", note: "pins in the wrong neighbourhood again", repeatOf: "s-u-3"},
	{key: "s-u-4", kind: "request", note: "Dark mode for the technician app, half of them work at night", weeks: 4},
	{key: "s-u-4r1", kind: "request", note: "night mode, the screen blinds them", repeatOf: "s-u-4", from: "Javier · Plagas Fuera · WhatsApp", weeks: 3},
	{key: "s-u-4r2", kind: "request", note: "dark theme for the app?", repeatOf: "s-u-4", weeks: 2},

	// Unthemed singletons: they never become a card.
	{key: "s-u-5", kind: "question", note: "Does Ruta talk to their accounting software?", weeks: 8},
	{key: "s-u-6", kind: "bug", note: "the help link in the footer is a 404", weeks: 4},
	{key: "s-u-7", kind: "chore", note: "Renew the domain before December", weeks: 3},

	// Not read by the Dumper yet.
	{key: "s-new-1", note: "Customer says the invoice total and the quote total don't match by 16%", unread: true},
	{key: "s-new-2", note: "can techs see tomorrow's jobs the night before?", from: "Lucía · Aires del Bajío · WhatsApp", unread: true},
	{key: "s-new-3", note: "Look at what Plagas Fuera does with their Google reviews", unread: true},
	{key: "s-new-4", note: "app crashed when attaching a video", body: "Pixel 6, Android 14, a 40 s video.", unread: true},
	{key: "s-new-5", note: "Ask the PAC about their status page", unread: true},

	// The global bucket: no team yet.
	{key: "s-g-1", kind: "idea", note: "A partner program for accountants who bring their clients to Ruta", body: "Three accountants already manage CFDI for 20+ of our customers each.", weeks: 1, bucket: true},
	{key: "s-g-2", kind: "idea", note: "Referral program: a business that brings another gets a month free", weeks: 2, bucket: true},
}
