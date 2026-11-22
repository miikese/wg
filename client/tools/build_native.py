#!/usr/bin/env python3
"""Export the actual Godot client; dependencies and signing remain local.
Install matching Godot 4.3 templates. Android also needs JDK 17 and SDK build tools.
Usage: python3 client/tools/build_native.py Windows|Android|all
Set GODOT, JAVA_HOME and ANDROID_HOME to installed tools when needed.
"""
import json
import os
from pathlib import Path
import subprocess
import sys
from check import ROOT, godot_binary, godot_env


def main():
    platform = sys.argv[1] if len(sys.argv) > 1 else 'all'
    if platform not in ['Windows', 'Android', 'all']:
        raise SystemExit('Choose Windows, Android, or all')
    subprocess.run([sys.executable, str(ROOT / 'client/tools/sync_content.py'), '--check'], check=True)
    env = godot_env()
    subprocess.run([godot_binary(), '--headless', '--path', str(ROOT / 'client'),
                    '--editor', '--quit'], env=env, check=True)
    if platform in ['Android', 'all']:
        java = Path(os.environ.get('JAVA_HOME', str(ROOT / '.devdata/jdk17'))).resolve()
        sdk = Path(os.environ.get('ANDROID_HOME', str(ROOT / '.devdata/android-sdk'))).resolve()
        if not (java / 'bin/java').exists() or not (sdk / 'platform-tools/adb').exists():
            raise SystemExit('Android needs JDK 17 and Android SDK. Set JAVA_HOME and ANDROID_HOME.')
        env['JAVA_HOME'] = str(java)
        env['ANDROID_HOME'] = str(sdk)
        env['PATH'] = str(java / 'bin') + os.pathsep + env.get('PATH', '')
        settings = Path(env['XDG_CONFIG_HOME']) / 'godot/editor_settings-4.3.tres'
        settings.parent.mkdir(parents=True, exist_ok=True)
        text = settings.read_text() if settings.exists() else '[gd_resource type="EditorSettings" format=3]\n\n[resource]\n'
        for key, value in [('java_sdk_path', java), ('android_sdk_path', sdk)]:
            setting = 'export/android/' + key
            lines = [line for line in text.splitlines() if not line.startswith(setting + ' =')]
            text = '\n'.join(lines) + '\n' + setting + ' = ' + json.dumps(str(value)) + '\n'
        settings.write_text(text)
        key = Path(env['XDG_DATA_HOME']) / 'godot/keystores/debug.keystore'
        key.parent.mkdir(parents=True, exist_ok=True)
        if not key.exists():
            subprocess.run([str(java / 'bin/keytool'), '-genkeypair', '-keystore', str(key),
                            '-storepass', 'android', '-alias', 'androiddebugkey', '-keypass', 'android',
                            '-dname', 'CN=Android Debug,O=Project Mission,C=US', '-keyalg', 'RSA',
                            '-keysize', '2048', '-validity', '10000'], env=env, check=True)
    targets = [('Windows', 'windows/ProjectMission.exe', '--export-release'),
               ('Android', 'android/ProjectMission-debug.apk', '--export-debug')]
    for name, relative, flag in targets:
        if platform not in ['all', name]:
            continue
        target = Path(os.environ.get('NATIVE_EXPORT_ROOT', str(ROOT / '.devdata/exports'))) / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run([godot_binary(), '--headless', '--path', str(ROOT / 'client'),
                        flag, name, str(target)], env=env, check=True)
        if not target.exists() or target.stat().st_size < 1_000_000:
            raise SystemExit('Missing export: ' + str(target))
        if name == 'Android':
            subprocess.run([str(sdk / 'build-tools/34.0.0/apksigner'), 'verify',
                            '--verbose', str(target)], env=env, check=True)
        print('BUILT', target, target.stat().st_size)


if __name__ == '__main__':
    main()
