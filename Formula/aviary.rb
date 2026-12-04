# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.82'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.82/aviary_v1.0.82_darwin_arm64.tar.gz'
      sha256 '27e41c6d7ae3de2e067b2187c4deb17dc939d76bd725682007d41570f7006741'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.82/aviary_v1.0.82_darwin_amd64.tar.gz'
      sha256 '490efea5a02d7c5ae6d40341e71129c6e5a6778008a5692f746a3e1b63a07ae6'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.82/aviary_v1.0.82_linux_arm64.tar.gz'
      sha256 '19cdf7ab8e3ebc9f542867bb0dc657511e7d1cb69c9371f677e9c8043161cb53'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.82/aviary_v1.0.82_linux_amd64.tar.gz'
      sha256 'a2638efef27cc83060cb6cb819ad980a82d5a9d821534d25c7f31981c8f5c801'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
