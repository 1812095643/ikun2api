# Compatibility only. No separate static site or deployment-specific alias.
location = /teacher-setup/start.html { return 302 /setup-assistant?from=skill&client=$arg_client; }
location = /teacher-setup { return 302 /setup-assistant; }
location = /teacher-setup/ { return 302 /setup-assistant; }
location = /teacher-setup/xinlian-teacher-setup.zip { return 302 /setup-assistant; }
