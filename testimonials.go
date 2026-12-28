package main

// Testimonial is a quote from the post-trek feedback form shared in the
// WhatsApp groups. These are not tied to a booking (unlike reviews), so they
// live here and are shown on the home page as they are.
type Testimonial struct {
	Quote string
	Trek  string
}

// testimonials is shown on the home page in this order. Add new ones here.
var testimonials = []Testimonial{
	{
		Trek: "Bhairava Durga Betta",
		Quote: "The leads are professional and passionate, making sure everyone is having a great time as well as learning along the way. " +
			"The location and paths for the treks are carefully curated by the team, chosen for a premium and rich experience. " +
			"Lot of banter and jokes along the way, making it feel personal and warm instead of just another “guide and group” setting.\n\n" +
			"Above all and most importantly, the safety first principle is what really makes the whole experience come together.",
	},
	{
		Trek:  "Bananthimari Betta",
		Quote: "Really loved the entire trek! It was so much fun and genuinely insightful. This being your first one, everything was well organised and well executed. You were always around and guided us really well.\n\nKudos to the entire team! Wishing you lots of success and many more amazing treks ahead.",
	},
	{
		Trek:  "Bhairava Durga Betta",
		Quote: "Very helpful and kind during the entire process.",
	},
}
