package domain

type AliyunCaptchaCredentials struct {
	AccessKeyID     string
	AccessKeySecret string
	SceneID         string
	Endpoint        string
}

type AliyunCaptchaVerifyResult struct {
	VerifyResult bool
	VerifyCode   string
	RequestID    string
}
