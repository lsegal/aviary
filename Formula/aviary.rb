# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.160'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.160/aviary_v1.0.160_darwin_arm64.tar.gz'
      sha256 '3b625bd5c4449e68354d1901d6162df4692b0ec7afd66cde1399559f3241ae10'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.160/aviary_v1.0.160_darwin_amd64.tar.gz'
      sha256 '2cc86ffff90a38806b6aaa1af26f5df00db9872d8505cf8085b7ec94040f743c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.160/aviary_v1.0.160_linux_arm64.tar.gz'
      sha256 '555ee400c10e1ad993a57dffd43caee851c0b0350bea91e71017b8d881a36cd9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.160/aviary_v1.0.160_linux_amd64.tar.gz'
      sha256 '752a1feff88559b77fbe970a787b97edfa6a2368f88b0fa10b40e71061829598'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
