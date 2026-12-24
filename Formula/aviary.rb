# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.282'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.282/aviary_v1.0.282_darwin_arm64.tar.gz'
      sha256 'df20b0f5db3b2cce30aabcecaf9abfe0b862353a67f314686bc707643f5d6edf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.282/aviary_v1.0.282_darwin_amd64.tar.gz'
      sha256 '39f2513206f863905357095c233c9166c03343fd9d9dc07432dcca40cec7438e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.282/aviary_v1.0.282_linux_arm64.tar.gz'
      sha256 'b534ee364b3935fe0cf972dc92ff7e1def7c22b8ec4159b3296e0ac240fc59b7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.282/aviary_v1.0.282_linux_amd64.tar.gz'
      sha256 'f43bcec82d2b3343a779cb9e44b373c722248bdcdb0640b10485931d4e9a4bde'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
