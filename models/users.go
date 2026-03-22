package models

import "go.mongodb.org/mongo-driver/v2/bson"

type UserCreds struct {
	Username string `json:"username" bson:"username"`
	Password string `json:"password" bson:"password"`
}

type UserProfile struct {
	ID       bson.ObjectID `json:"id" bson:"_id"`
	UserName string        `json:"username" bson:"username" required:"true"`
	Password string        `json:"password" bson:"password" required:"true"`
	Email    string        `json:"email" bson:"email" required:"true"`
	Age      int           `json:"age" bson:"age"`
	Gender   string        `json:"gender" bson:"gender"`
}
