# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.284'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.284/aviary_v1.0.284_darwin_arm64.tar.gz'
      sha256 'f5d1369417e3a2a9aacfe59d45d3363af05182405b7042972cbe29bb9fef9fa9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.284/aviary_v1.0.284_darwin_amd64.tar.gz'
      sha256 '531893f2e3f629a2e92d59f6facab419f9c78441557a4d8cc5bbe26700cf8e61'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.284/aviary_v1.0.284_linux_arm64.tar.gz'
      sha256 '78f6047bb70037007c5000614151596f441172182bcb7439bc9b8e201d9099e0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.284/aviary_v1.0.284_linux_amd64.tar.gz'
      sha256 'af4f1187e02fe6ee99e23f4c23262b396dd5a7140a54632dc8266c83afee36ce'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
