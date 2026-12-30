# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.356'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.356/aviary_v1.0.356_darwin_arm64.tar.gz'
      sha256 '34e9890415358eeba0c5af60cc1401a0c98dbde68c9d85104b6ff9675f638595'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.356/aviary_v1.0.356_darwin_amd64.tar.gz'
      sha256 '3a2af10727e95e12aa401b58215e54617b4d17b5b80b5eeb674f71f44ff9ae9a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.356/aviary_v1.0.356_linux_arm64.tar.gz'
      sha256 '7ccfd4d314f2ee439b6dd9cb45b46812835d40e8de1e08550369bb3bf074b8a6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.356/aviary_v1.0.356_linux_amd64.tar.gz'
      sha256 'd641413786895106e3afeafcd9c1f87516801a7254fce9a5edfd888afef08a5a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
