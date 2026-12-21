# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.270'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.270/aviary_v1.0.270_darwin_arm64.tar.gz'
      sha256 '5f7a6319799cbc270f82c276f5e0edfa9c284b6c9c8a8ebbf87100a1eb73d080'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.270/aviary_v1.0.270_darwin_amd64.tar.gz'
      sha256 '07d98a99110f0d299d609f16499a32739c2bf0d30e24ded787dc95c3b9678d29'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.270/aviary_v1.0.270_linux_arm64.tar.gz'
      sha256 '0f2fc8175e51c9802665cbaa88c8a23d006597e00b44bc0a5cc9fcb3ef5be24c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.270/aviary_v1.0.270_linux_amd64.tar.gz'
      sha256 '01fe1091bcc6180a2804f251d19988b5b1962046462284b63130384eda6eb208'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
