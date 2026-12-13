# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.177'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.177/aviary_v1.0.177_darwin_arm64.tar.gz'
      sha256 '636170608c3fe0cce30ca32d9feedd95f3f9744ca3e4541811c32f846a8af858'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.177/aviary_v1.0.177_darwin_amd64.tar.gz'
      sha256 '921e944e08f785f1d07f5c241554370a8ca477596bfb6545b91e37497be88a08'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.177/aviary_v1.0.177_linux_arm64.tar.gz'
      sha256 '0835bfa9ee075f2666d804bbeee09e672b91b9b694980ba57c61c9a77c1a0e27'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.177/aviary_v1.0.177_linux_amd64.tar.gz'
      sha256 '55a9031c2445ee58186a511879e7e023450bdc648751eb710a52c8ed09e9f709'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
