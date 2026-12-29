# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.353'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.353/aviary_v1.0.353_darwin_arm64.tar.gz'
      sha256 'bfc29013406a9787d9e70e9ddc6aa2accda2d5e6ededd6e5b1efbb65babf56dc'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.353/aviary_v1.0.353_darwin_amd64.tar.gz'
      sha256 '07320794a94f5d187ef5bf0c4043e190310a0833743b1881f996a0c6282d30ef'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.353/aviary_v1.0.353_linux_arm64.tar.gz'
      sha256 '58df0f9acd2e208df2b887d296f97534421c741f0c317216449d7c467efda7bb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.353/aviary_v1.0.353_linux_amd64.tar.gz'
      sha256 '96c8a887097da40e6aeac060aebe18c93511b73bdde66e88e3440eedc817e2f7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
