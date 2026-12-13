package models

type PushSubscription struct {
	Id        int
	ProjectId string
	MemberId  int
	Endpoint  string
	P256dh    string
	Auth      string
}
