# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.54'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.54/aviary_v1.0.54_darwin_arm64.tar.gz'
      sha256 '8566d15828a0b01ff7e99d883ff5df0253167d8673c4c555cff068446ee3ff74'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.54/aviary_v1.0.54_darwin_amd64.tar.gz'
      sha256 'ecb7161d1dede60b930da4b1eee3fea4d89db21f253156214d7f7d2d4df9a57b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.54/aviary_v1.0.54_linux_arm64.tar.gz'
      sha256 'ea91d45711333af9c6eba26ec1a25ac681d81b7e8b8c4405a4be1f09ebd340eb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.54/aviary_v1.0.54_linux_amd64.tar.gz'
      sha256 'ce203e080581ac86f0cc0e9ba401ab3b62bce325f872418bbe15af0c21cef16f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
