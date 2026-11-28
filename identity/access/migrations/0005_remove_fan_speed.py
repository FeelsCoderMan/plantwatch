# Removes read:fan_speed and write:fan_speed from the catalog: variable fan
# speed won't be built, so nothing ever checked them. Their grant
# rows, active and revoked, are deleted: they granted nothing, and a row
# naming a capability outside the catalog would break the admin.

from django.db import migrations, models

REMOVED = ["read:fan_speed", "write:fan_speed"]


def delete_fan_speed_grants(apps, schema_editor):
    apps.get_model("access", "CapabilityGrant").objects.filter(capability__in=REMOVED).delete()


class Migration(migrations.Migration):

    dependencies = [
        ('access', '0004_grant_time_settable'),
    ]

    operations = [
        migrations.RunPython(delete_fan_speed_grants, migrations.RunPython.noop),
        migrations.AlterField(
            model_name='capabilitygrant',
            name='capability',
            field=models.CharField(choices=[('read:sensor', 'See sensor readings'), ('read:relay', 'See relay states'), ('read:thermocouple', 'See thermocouple readings'), ('read:events', 'See the event log'), ('read:device_status', 'See device status'), ('write:relay', 'Switch relays'), ('write:thresholds', 'Change Fan control settings'), ('write:reset', 'Reset devices'), ('read:users', 'See users and their capabilities'), ('write:users', 'Manage users and their capabilities')], max_length=64),
        ),
    ]
