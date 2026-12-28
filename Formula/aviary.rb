# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.345'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.345/aviary_v1.0.345_darwin_arm64.tar.gz'
      sha256 'bd9ace20f90091959ba57a7050698a05d764f8b701121dcd73cb3b67dd1c89e5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.345/aviary_v1.0.345_darwin_amd64.tar.gz'
      sha256 '913d50fe2ab13a588ce8423de81669f55534c026d8be74aeb0456ac5ba315aad'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.345/aviary_v1.0.345_linux_arm64.tar.gz'
      sha256 '859a16049fa9f446ca2212412470a8adeb2f4e774938583a1160450edc5c7349'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.345/aviary_v1.0.345_linux_amd64.tar.gz'
      sha256 'd9939e39bdedeac2c1b63fd6ea4a826aabd59dcf04d1a590d04a5f57e34f58aa'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
