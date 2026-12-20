# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.248'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.248/aviary_v1.0.248_darwin_arm64.tar.gz'
      sha256 'aab05e4b1e640432550bd375fe920d5ed65eec827e3a28d7a4a9d7c249f6fd2c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.248/aviary_v1.0.248_darwin_amd64.tar.gz'
      sha256 '9ebd796f76b3afd7402db8c6898d3f70425f6fec5573ac120c99cf349df5b6f6'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.248/aviary_v1.0.248_linux_arm64.tar.gz'
      sha256 '344a4f9652026c9d5b8e2d6b61b10df81856715fa0d53ebbb2122b1c9f1eb3e4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.248/aviary_v1.0.248_linux_amd64.tar.gz'
      sha256 'f864e0a98492d607a42991fbc67abc47bb71d194e7841a72ab084e64a2ee9df9'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
