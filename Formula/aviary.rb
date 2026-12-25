# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.313'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.313/aviary_v1.0.313_darwin_arm64.tar.gz'
      sha256 'fed59c53735d06ca00613b079e5c3f44c8efcc1f8d0cd63b3928c7886854a652'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.313/aviary_v1.0.313_darwin_amd64.tar.gz'
      sha256 'c318ea59962418824582c3348be04084282d8d51bd5703bd23dfb1681edb36ef'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.313/aviary_v1.0.313_linux_arm64.tar.gz'
      sha256 '4a8cc1b1503fcaf8449cf1311acf26fb673af29aa49494b98d6bb2bd494411ab'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.313/aviary_v1.0.313_linux_amd64.tar.gz'
      sha256 '61596acec897b3e08c73b152f4266d56cef5767399015ce1a7b5e6952c21d8ec'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
