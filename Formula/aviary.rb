# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.354'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.354/aviary_v1.0.354_darwin_arm64.tar.gz'
      sha256 '58b0884bb99f9b4ec3f0339c5deb9ad063064d024492a65497e972d4fc86d3ad'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.354/aviary_v1.0.354_darwin_amd64.tar.gz'
      sha256 'b0b62d20101b89e47cb70cca01510a71a8ce9c7be05456e2a19571a9836b7203'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.354/aviary_v1.0.354_linux_arm64.tar.gz'
      sha256 'eb274e1201e9d543069538802b9740c9ebdbd653837115a3745a3003c0e888e7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.354/aviary_v1.0.354_linux_amd64.tar.gz'
      sha256 '48e003da77d91c35b1ede8eb40c0f78555230a08c74fe7b9e331772d1c52e6d8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
