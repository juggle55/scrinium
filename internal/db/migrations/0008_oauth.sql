-- 0008: signing in at the mail provider instead of storing a password.
-- With auth_method 'xoauth2', secret_enc holds a refresh token of this
-- provider, or NULL after the provider has ended the permission.
ALTER TABLE accounts ADD COLUMN oauth_provider TEXT;
